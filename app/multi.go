package main

// Partage multijoueur.
// En multi, seul le jeu de l'hôte enregistre la population de la réserve : chez les invités, le fichier
// animal_population_N ne bouge pas (et la réserve indiquée reste celle de leur partie solo).
// L'hôte active « Je suis l'hôte » : son tracker envoie sa sauvegarde de population (lecture seule,
// protégée par un code). L'invité colle le code : son tracker suit alors la population de l'hôte.
// Les prélèvements, tirs, statistiques et sessions de chacun restent lus dans ses propres sauvegardes.
// La connexion passe par Radmin VPN (réseau virtuel gratuit, adresses 26.x.x.x) : rien à ouvrir sur la box,
// et le partage ne répond qu'aux PC du réseau Radmin.

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	mpPort      = 47812
	mpAlive     = 20 * 1000      // ms : au-delà, l'hôte est considéré comme perdu
	guestGiveUp = 15 * 60 * 1000 // ms : invité sans hôte depuis tout ce temps → multi sur Off
	mpMaxBytes  = 64 << 20
)

type mpState struct {
	// hôte
	srv    *http.Server
	srvErr string
	peers  map[string]int64 // adresse de l'invité -> dernier passage (ms)
	popRaw []byte           // dernière sauvegarde de population lue (réserve actuelle)
	popRes int
	popMod int64
	// invité
	state   string // off / connecting / ok / nores / badcode / unreachable / badformat
	lastOK  int64
	failAt  int64 // première tentative ratée d'affilée (hôte injoignable ou code refusé)
	remote  bool  // la population affichée vient de l'hôte
	hostRes int
	hostMod int64
	hostVer string
	// partie entre amis (party.go)
	party     map[string]*Player
	seenKill  map[string]bool
	steamName string
	steamAt   int64
}

// MpView : état résumé envoyé à l'interface avec chaque vue.
type MpView struct {
	Mode  string `json:"mode"`
	State string `json:"state"`
	Peers int    `json:"peers"`
	Party int    `json:"party"` // nombre d'amis dans la partie
}

// ---------- réglages ----------

func newMpKey() string {
	const abc = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, 6)
	rand.Read(b)
	for i := range b {
		b[i] = abc[int(b[i])%len(abc)]
	}
	return string(b)
}

// parseJoin lit un code « adresse:port/CODE » (le port est facultatif).
func parseJoin(s string) (addr, key string, err error) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "http://"), "https://")
	i := strings.LastIndex(s, "/")
	if i <= 0 || i == len(s)-1 {
		return "", "", errors.New("format")
	}
	addr, key = strings.TrimSpace(s[:i]), strings.ToUpper(strings.TrimSpace(s[i+1:]))
	if _, _, e := net.SplitHostPort(addr); e != nil {
		addr = net.JoinHostPort(strings.Trim(addr, "[]"), strconv.Itoa(mpPort))
	}
	if h, _, _ := net.SplitHostPort(addr); h == "" {
		return "", "", errors.New("format")
	}
	return addr, key, nil
}

// ---------- côté hôte ----------

// keepPopRaw garde la sauvegarde de population lue, pour l'envoyer aux invités.
func (mo *Monitor) keepPopRaw(res int, b []byte, mod int64) {
	mo.mp.popRaw, mo.mp.popRes, mo.mp.popMod = b, res, mod
}

// applyMp démarre ou arrête le partage selon les réglages (appelé avec le verrou).
func (mo *Monitor) applyMp() {
	mo.mp.failAt = 0 // nouveau mode ou nouveau code : on repart de zéro
	host := mo.settings.MpMode == "host"
	if host && mo.mp.srv == nil {
		if mo.settings.MpKey == "" {
			mo.settings.MpKey = newMpKey()
			mo.saveSettings()
		}
		mo.mp.peers = map[string]int64{}
		mo.mp.srvErr = ""
		ln, err := net.Listen("tcp", fmt.Sprintf(":%d", mpPort))
		if err != nil {
			mo.mp.srvErr = "port"
			logError("partage : port %d indisponible : %v", mpPort, err)
			return
		}
		mux := http.NewServeMux()
		mux.HandleFunc("/cotw/pop", mo.servePop)
		mux.HandleFunc("/cotw/sync", mo.serveSync)
		mo.mp.srv = &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 60 * time.Second}
		go mo.mp.srv.Serve(ln)
	}
	if !host && mo.mp.srv != nil {
		mo.mp.srv.Close()
		mo.mp.srv = nil
	}
	if mo.settings.MpMode == "off" || mo.settings.MpMode == "" {
		mo.mp.party = nil
	}
	if mo.settings.MpMode != "guest" {
		mo.leaveHost()
		mo.mp.state = "off"
	} else if mo.mp.state == "off" || mo.mp.state == "" {
		mo.mp.state = "connecting"
	}
}

func (mo *Monitor) servePop(w http.ResponseWriter, r *http.Request) {
	defer catchPanic("partage")
	if !allowedPeer(r.RemoteAddr) {
		http.Error(w, "radmin", http.StatusForbidden)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "", http.StatusMethodNotAllowed)
		return
	}
	var (
		body    []byte
		res     = -1
		mod     int64
		allowed bool
	)
	mo.safe("partage", func() {
		key := strings.ToUpper(r.URL.Query().Get("k"))
		allowed = mo.settings.MpKey != "" && subtle.ConstantTimeCompare([]byte(key), []byte(mo.settings.MpKey)) == 1
		if !allowed {
			return
		}
		ip, _, _ := net.SplitHostPort(r.RemoteAddr)
		old := len(mo.livePeers())
		mo.mp.peers[ip] = time.Now().UnixMilli()
		if len(mo.livePeers()) != old {
			mo.bump()
		}
		if mo.mp.popRaw != nil && mo.mp.popRes == mo.current {
			body, res, mod = mo.mp.popRaw, mo.mp.popRes, mo.mp.popMod
		}
	})
	w.Header().Set("X-App", "cotw-tracker")
	w.Header().Set("X-App-Version", AppVersion)
	if !allowed {
		http.Error(w, "code", http.StatusForbidden)
		return
	}
	w.Header().Set("X-Reserve", strconv.Itoa(res))
	if body == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("X-Mod", strconv.FormatInt(mod, 10))
	if r.URL.Query().Get("mod") == strconv.FormatInt(mod, 10) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Write(body)
}

func (mo *Monitor) livePeers() []string {
	now := time.Now().UnixMilli()
	var out []string
	for ip, t := range mo.mp.peers {
		if now-t < 30*1000 {
			out = append(out, ip)
		}
	}
	sort.Strings(out)
	return out
}

// radminIP : adresse de ce PC sur Radmin VPN (toujours en 26.x.x.x), ou "" si Radmin n'est pas lancé.
func radminIP() string {
	ifs, _ := net.Interfaces()
	for _, it := range ifs {
		if it.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, _ := it.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && isRadmin(n.IP) {
				return n.IP.String()
			}
		}
	}
	return ""
}

func isRadmin(ip net.IP) bool {
	v4 := ip.To4()
	return v4 != nil && v4[0] == 26
}

// allowedPeer : seuls les PC du réseau Radmin (et ce PC) peuvent lire la population.
func allowedPeer(remote string) bool {
	h, _, _ := net.SplitHostPort(remote)
	ip := net.ParseIP(h)
	return ip != nil && (ip.IsLoopback() || isRadmin(ip))
}

// ---------- côté invité ----------

// remoteActive : la population vient de l'hôte (connexion récente).
func (mo *Monitor) remoteActive() bool {
	return mo.mp.remote && time.Now().UnixMilli()-mo.mp.lastOK < mpAlive
}

// leaveHost revient aux sauvegardes locales (appelé avec le verrou).
func (mo *Monitor) leaveHost() {
	if !mo.mp.remote {
		return
	}
	mo.mp.remote = false
	r := mo.mp.hostRes
	delete(mo.baseline, r) // pas de faux « apparus / disparus » en changeant de source
	delete(mo.pops, r)
	delete(mo.animalsInfo, r)
	mo.stamps = map[string]fileStamp{} // relit la réserve et la population locales
	mo.bump()
}

// guestLoop interroge l'hôte toutes les 3 s quand « Je suis invité » est choisi.
func (mo *Monitor) guestLoop() {
	c := &http.Client{Timeout: 10 * time.Second}
	for {
		mo.guestPoll(c)
		time.Sleep(3 * time.Second)
	}
}

func (mo *Monitor) guestPoll(c *http.Client) {
	defer catchPanic("invité")
	var (
		mode, join string
		lastMod    int64
		lastRes    int
		remote     bool
	)
	mo.safe("invité", func() {
		mode, join, lastMod, lastRes, remote = mo.settings.MpMode, mo.settings.MpJoin, mo.mp.hostMod, mo.mp.hostRes, mo.mp.remote
		if mode == "guest" && mo.mp.remote && !mo.remoteActive() {
			mo.leaveHost() // hôte perdu : retour à la population locale
		}
	})
	if mode != "guest" {
		return
	}
	setState := func(s string) {
		mo.safe("invité", func() {
			// hôte injoignable ou code refusé pendant 15 min : la partie est finie, retour sur Off
			now := time.Now().UnixMilli()
			if mo.mp.failAt == 0 {
				mo.mp.failAt = now
			} else if now-mo.mp.failAt > guestGiveUp {
				mo.mp.failAt = 0
				mo.mpOff("hôte injoignable depuis 15 min")
				return
			}
			if mo.mp.state != s {
				mo.mp.state = s
				mo.bump()
			}
		})
	}
	addr, key, err := parseJoin(join)
	if err != nil {
		setState("badformat")
		return
	}
	u := fmt.Sprintf("http://%s/cotw/pop?k=%s", addr, key)
	if remote {
		u += fmt.Sprintf("&mod=%d&res=%d", lastMod, lastRes)
	}
	resp, err := c.Get(u)
	if err != nil {
		setState("unreachable")
		return
	}
	defer resp.Body.Close()
	if resp.Header.Get("X-App") != "cotw-tracker" {
		setState("unreachable")
		return
	}
	res, _ := strconv.Atoi(resp.Header.Get("X-Reserve"))
	mod, _ := strconv.ParseInt(resp.Header.Get("X-Mod"), 10, 64)
	ver := resp.Header.Get("X-App-Version")
	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusNotModified || resp.StatusCode == http.StatusNoContent {
		defer mo.guestSync(c, addr, key)
	}
	switch resp.StatusCode {
	case http.StatusForbidden:
		setState("badcode")
	case http.StatusNoContent:
		mo.safe("invité", func() {
			mo.mp.lastOK, mo.mp.hostVer, mo.mp.failAt = time.Now().UnixMilli(), ver, 0
			if mo.mp.state != "nores" {
				mo.mp.state = "nores"
				mo.bump()
			}
		})
	case http.StatusNotModified:
		mo.safe("invité", func() {
			mo.mp.lastOK, mo.mp.hostVer, mo.mp.failAt = time.Now().UnixMilli(), ver, 0
			if mo.mp.state != "ok" {
				mo.mp.state = "ok"
				mo.bump()
			}
		})
	case http.StatusOK:
		b, err := io.ReadAll(io.LimitReader(resp.Body, mpMaxBytes))
		if err != nil {
			setState("unreachable")
			return
		}
		d, err := ReadSave(b)
		if err != nil || res < 0 {
			setState("unreachable")
			return
		}
		mo.safe("invité", func() {
			if mo.settings.MpMode != "guest" {
				return
			}
			if !mo.mp.remote || mo.mp.hostRes != res {
				// on passe des données locales (ou d'une autre réserve) à celles de l'hôte
				delete(mo.baseline, res)
				delete(mo.baseline, mo.mp.hostRes)
			}
			mo.mp.remote, mo.mp.hostRes, mo.mp.hostMod, mo.mp.hostVer = true, res, mod, ver
			mo.mp.lastOK, mo.mp.state, mo.mp.failAt = time.Now().UnixMilli(), "ok", 0
			if mo.current != res {
				mo.current = res
				mo.stamps["found_need_zones_adf"] = fileStamp{}
			}
			mo.ingestPopulation(res, first(d), mod)
			mo.bump()
		})
	default:
		setState("unreachable")
	}
}

// ---------- pour l'interface ----------

func (mo *Monitor) mpView() MpView {
	v := MpView{Mode: mo.settings.MpMode, State: mo.mp.state, Party: mo.partyCount()}
	if v.Mode == "" {
		v.Mode = "off"
	}
	if v.Mode == "host" {
		v.State = "on"
		if mo.mp.srv == nil {
			v.State = "error"
		}
		v.Peers = len(mo.livePeers())
	}
	if v.Mode == "guest" && mo.remoteActive() {
		v.State = "ok"
	}
	return v
}

func (mo *Monitor) mpInfo() map[string]interface{} {
	rip := radminIP()
	code := ""
	if rip != "" && mo.settings.MpKey != "" {
		code = rip + "/" + mo.settings.MpKey
	}
	v := mo.mpView()
	out := map[string]interface{}{
		"mode": v.Mode, "state": v.State, "peers": mo.livePeers(), "code": code, "radmin": rip,
		"join": mo.settings.MpJoin, "err": mo.mp.srvErr, "hostVer": mo.mp.hostVer,
		"name": mo.settings.MpName, "autoName": mo.playerName(),
	}
	if v.Mode == "guest" && mo.remoteActive() {
		out["res"] = mo.mp.hostRes
	}
	out["outdated"] = mo.outdated()
	return out
}

// mpOff repasse le multi sur « Off » : à chaque lancement du tracker et quand la partie est finie
// (jeu fermé). Le code de l'hôte et celui collé par l'invité sont gardés : un clic suffit pour reprendre.
func (mo *Monitor) mpOff(why string) {
	if mo.settings.MpMode == "off" || mo.settings.MpMode == "" {
		return
	}
	diag("multi : retour sur Off (%s)", why)
	mo.settings.MpMode = "off"
	mo.saveSettings()
	mo.applyMp()
	mo.bump()
}

// outdated : les joueurs de la partie dont le tracker est plus ancien que celui-ci.
func (mo *Monitor) outdated() []map[string]string {
	out := []map[string]string{}
	for _, p := range mo.partyOthers() {
		if p.Ver == "" || newer(AppVersion, p.Ver) {
			out = append(out, map[string]string{"name": p.Name, "ver": p.Ver})
		}
	}
	return out
}

func (mo *Monitor) handleMp(w http.ResponseWriter, r *http.Request) {
	b := []byte("{}")
	mo.safe("api multi", func() {
		if r.Method == http.MethodPost {
			var in struct {
				Mode   *string `json:"mode"`
				Join   *string `json:"join"`
				NewKey bool    `json:"newKey"`
				Name   *string `json:"name"`
			}
			if json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&in) == nil {
				if in.Mode != nil && (*in.Mode == "off" || *in.Mode == "host" || *in.Mode == "guest") {
					mo.settings.MpMode = *in.Mode
				}
				if in.Join != nil && len(*in.Join) < 300 {
					mo.settings.MpJoin = strings.TrimSpace(*in.Join)
					mo.leaveHost()
					mo.mp.state, mo.mp.hostMod = "connecting", 0
				}
				if in.Name != nil && len(*in.Name) <= 40 {
					mo.settings.MpName = strings.TrimSpace(*in.Name)
				}
				if in.NewKey {
					mo.settings.MpKey = newMpKey()
					mo.mp.peers = map[string]int64{}
				}
				mo.saveSettings()
				mo.applyMp()
				mo.bump()
			}
		}
		b, _ = json.Marshal(mo.mpInfo())
	})
	w.Header().Set("Content-Type", "application/json")
	w.Write(b)
}
