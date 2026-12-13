package main

// Page mobile : suivre le fil depuis un téléphone ou une tablette sur le même Wi-Fi.
// Serveur à part (port 47813), éteint par défaut, en lecture seule : il ne répond qu'aux appareils
// du réseau local (adresses privées) et seulement avec le code contenu dans le QR code.
// Le serveur de l'interface du PC (127.0.0.1:47811) reste fermé au réseau.

import (
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"time"
)

const mobPort = 47813

//go:embed ui/mobile.html
var mobileHTML []byte

//go:embed ui/m-icon.png
var mobileIcon []byte

//go:embed ui/nosleep.mp4
var noSleepMP4 []byte

//go:embed ui/nosleep.webm
var noSleepWebM []byte

type mobState struct {
	srv     *http.Server
	err     string
	clients map[string]int64 // adresse -> dernier passage (ms)
}

func newMobKey() string {
	const abc = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, 8)
	rand.Read(b)
	for i := range b {
		b[i] = abc[int(b[i])%len(abc)]
	}
	return string(b)
}

// lanIPs : adresses IPv4 privées de ce PC, la plus probable (celle de la route vers Internet) en premier.
func lanIPs() []string {
	var out []string
	seen := map[string]bool{}
	if c, err := net.Dial("udp4", "192.0.2.1:9"); err == nil { // aucun paquet n'est envoyé
		if a, ok := c.LocalAddr().(*net.UDPAddr); ok && lanOK(a.IP) {
			out = append(out, a.IP.String())
			seen[a.IP.String()] = true
		}
		c.Close()
	}
	ifs, _ := net.Interfaces()
	for _, it := range ifs {
		if it.Flags&net.FlagUp == 0 || it.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := it.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && lanOK(n.IP) && !seen[n.IP.String()] {
				out = append(out, n.IP.String())
				seen[n.IP.String()] = true
			}
		}
	}
	return out
}

func lanOK(ip net.IP) bool {
	v4 := ip.To4()
	return v4 != nil && v4.IsPrivate() && !isRadmin(v4)
}

// mobPeerOK : seuls ce PC et les appareils du réseau local peuvent lire la page.
func mobPeerOK(remote string) bool {
	h, _, _ := net.SplitHostPort(remote)
	ip := net.ParseIP(h)
	if ip == nil || isRadmin(ip) {
		return false
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
}

// applyMobile démarre ou arrête le serveur mobile selon les réglages (appelé avec le verrou).
func (mo *Monitor) applyMobile() {
	on := mo.settings.MobileOn
	if on && mo.mob.srv == nil {
		if mo.settings.MobileKey == "" {
			mo.settings.MobileKey = newMobKey()
			mo.saveSettings()
		}
		mo.mob.err = ""
		mo.mob.clients = map[string]int64{}
		ln, err := net.Listen("tcp4", fmt.Sprintf(":%d", mobPort))
		if err != nil {
			mo.mob.err = "port"
			logError("mobile : port %d indisponible : %v", mobPort, err)
			return
		}
		mo.mob.srv = &http.Server{Handler: mo.mobileMux(), ReadHeaderTimeout: 5 * time.Second}
		go mo.mob.srv.Serve(ln)
		diag("mobile : page ouverte sur le port %d", mobPort)
	}
	if !on && mo.mob.srv != nil {
		mo.mob.srv.Close()
		mo.mob.srv = nil
		mo.mob.clients = nil
		diag("mobile : page fermée")
	}
}

func (mo *Monitor) mobileMux() *http.ServeMux {
	mux := http.NewServeMux()
	guard := func(needKey bool, h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if !mobPeerOK(r.RemoteAddr) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			if needKey {
				mo.mu.Lock()
				key := mo.settings.MobileKey
				ok := key != "" && subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("k")), []byte(key)) == 1
				if ok && mo.mob.clients != nil {
					h, _, _ := net.SplitHostPort(r.RemoteAddr)
					mo.mob.clients[h] = time.Now().UnixMilli()
				}
				mo.mu.Unlock()
				if !ok {
					http.Error(w, "bad key", http.StatusForbidden)
					return
				}
			}
			h(w, r)
		}
	}
	file := func(ct string, b []byte) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", ct)
			w.Header().Set("Cache-Control", "max-age=86400")
			w.Write(b)
		}
	}
	mux.HandleFunc("/", guard(false, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(mobileHTML)
	}))
	mux.HandleFunc("/m/icon.png", guard(false, file("image/png", mobileIcon)))
	mux.HandleFunc("/m/nosleep.mp4", guard(false, file("video/mp4", noSleepMP4)))
	mux.HandleFunc("/m/nosleep.webm", guard(false, file("video/webm", noSleepWebM)))
	icons := http.StripPrefix("/icons/", http.FileServer(http.Dir(filepath.Join(exeDir(), "icons"))))
	mux.HandleFunc("/icons/", guard(false, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "max-age=86400")
		icons.ServeHTTP(w, r)
	}))
	mux.HandleFunc("/manifest.json", guard(false, func(w http.ResponseWriter, r *http.Request) {
		start := "/"
		if k := r.URL.Query().Get("k"); len(k) <= 16 {
			start = "/#" + k
		}
		w.Header().Set("Content-Type", "application/manifest+json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"name": "COTW Tracker", "short_name": "COTW Tracker", "start_url": start, "display": "standalone",
			"background_color": "#0f1113", "theme_color": "#0f1113",
			"icons": []map[string]string{{"src": "/m/icon.png", "sizes": "256x256", "type": "image/png"}},
		})
	}))
	mux.HandleFunc("/m/i18n", guard(true, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(GD.I18nRaw)
	}))
	mux.HandleFunc("/m/state", guard(true, func(w http.ResponseWriter, r *http.Request) {
		// ?v=N : la page a déjà la version N -> 204 si rien n'a changé (relecture légère toutes les 2 s)
		if v := r.URL.Query().Get("v"); v != "" {
			mo.mu.Lock()
			same := v == strconv.FormatInt(mo.version, 10)
			mo.mu.Unlock()
			if same {
				w.Header().Set("Cache-Control", "no-store")
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		b := []byte("{}")
		mo.safe("mobile", func() { b, _ = json.Marshal(mo.mobileView()) })
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(b)
	}))
	mux.HandleFunc("/m/stream", guard(true, func(w http.ResponseWriter, r *http.Request) {
		fl, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "stream", 500)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		c := make(chan int64, 4)
		mo.mu.Lock()
		mo.subs[c] = true
		ver := mo.version
		mo.mu.Unlock()
		defer func() { mo.mu.Lock(); delete(mo.subs, c); mo.mu.Unlock() }()
		fmt.Fprintf(w, "data: %d\n\n", ver)
		fl.Flush()
		ping := time.NewTicker(15 * time.Second)
		defer ping.Stop()
		for {
			select {
			case v := <-c:
				fmt.Fprintf(w, "data: %d\n\n", v)
				fl.Flush()
			case <-ping.C:
				if h, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
					mo.mu.Lock()
					if mo.mob.clients != nil {
						mo.mob.clients[h] = time.Now().UnixMilli()
					}
					mo.mu.Unlock()
				}
				fmt.Fprint(w, ": ping\n\n")
				fl.Flush()
			case <-r.Context().Done():
				return
			}
		}
	}))
	return mux
}

// MobileView : ce que la page mobile affiche (réserve où l'on joue + fil).
type MobileView struct {
	Version     int64             `json:"version"`
	Lang        string            `json:"lang"`
	Theme       string            `json:"theme"`
	Weight      string            `json:"weight"`
	Clock       string            `json:"clock"`
	Playing     bool              `json:"playing"`
	Live        bool              `json:"live"`
	Reserve     int               `json:"reserve"`
	ReserveKey  string            `json:"reserveKey"`
	ReserveName string            `json:"reserveName"`
	Unknown     bool              `json:"unknown,omitempty"`
	HasPop      bool              `json:"hasPop"`
	Total       int               `json:"total"`
	Dia         int               `json:"dia"`
	GO          int               `json:"go"`
	Rare        int               `json:"rare"`
	VRare       int               `json:"vrare"`
	GameTime    float64           `json:"gameTime"`
	Streak      int               `json:"streak"`
	Unharvested int               `json:"unharvested"`
	Events      []Event           `json:"events"`
	Names       map[string]string `json:"names"`
	Mp          MpView            `json:"mp"`
}

func (mo *Monitor) mobileView() *MobileView {
	v := mo.View(-1)
	m := &MobileView{Version: v.Version, Lang: mo.settings.Lang, Theme: mo.settings.Theme, Weight: mo.settings.Weight,
		Clock: mo.settings.Clock, Playing: v.Playing, Live: v.Playing && v.Reserve == v.Current, Reserve: v.Reserve,
		ReserveKey: v.ReserveKey, ReserveName: v.ReserveName, Unknown: v.Unknown, HasPop: v.HasPop, Total: v.Total,
		Dia: v.Dia, GO: v.GO, Rare: v.Rare, VRare: v.VRare, GameTime: v.GameTime, Streak: v.Streak,
		Unharvested: v.Unharvested, Mp: v.Mp, Names: map[string]string{}}
	m.Events = v.Events
	if len(m.Events) > 200 {
		m.Events = m.Events[:200]
	}
	for _, e := range m.Events {
		if e.Sp != "" {
			m.Names[e.Sp] = v.Names[e.Sp]
		}
	}
	return m
}

// ---------- réglage dans l'interface du PC ----------

type mobInfo struct {
	On      bool     `json:"on"`
	Key     string   `json:"key"`
	URLs    []string `json:"urls"`
	Err     string   `json:"err,omitempty"`
	Clients int      `json:"clients"`
}

func (mo *Monitor) mobileInfo() mobInfo {
	in := mobInfo{On: mo.settings.MobileOn, Key: mo.settings.MobileKey, Err: mo.mob.err}
	if in.On {
		for _, ip := range lanIPs() {
			in.URLs = append(in.URLs, "http://"+ip+":"+strconv.Itoa(mobPort)+"/#"+in.Key)
		}
		if len(in.URLs) == 0 && in.Err == "" {
			in.Err = "nolan"
		}
		now := time.Now().UnixMilli()
		for h, t := range mo.mob.clients {
			if now-t < 40*1000 && h != "127.0.0.1" {
				in.Clients++
			}
		}
	}
	return in
}

func (mo *Monitor) handleMobile(w http.ResponseWriter, r *http.Request) {
	b := []byte("{}")
	mo.safe("api mobile", func() {
		if r.Method == http.MethodPost {
			var in struct {
				On     *bool `json:"on"`
				NewKey bool  `json:"newKey"`
			}
			if json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&in) == nil {
				if in.On != nil {
					mo.settings.MobileOn = *in.On
				}
				if in.NewKey {
					mo.settings.MobileKey = newMobKey()
					mo.mob.clients = map[string]int64{}
					if mo.mob.srv != nil { // ferme les pages ouvertes avec l'ancien code
						mo.mob.srv.Close()
						mo.mob.srv = nil
					}
				}
				mo.saveSettings()
				mo.applyMobile()
			}
		}
		b, _ = json.Marshal(mo.mobileInfo())
	})
	w.Header().Set("Content-Type", "application/json")
	w.Write(b)
}

// handleMobileQR : QR code (SVG) d'une des adresses de la page mobile.
func (mo *Monitor) handleMobileQR(w http.ResponseWriter, r *http.Request) {
	var urls []string
	mo.safe("qr mobile", func() { urls = mo.mobileInfo().URLs })
	i, _ := strconv.Atoi(r.URL.Query().Get("i"))
	if i < 0 || i >= len(urls) {
		http.NotFound(w, r)
		return
	}
	q, err := qrEncode(urls[i])
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "no-store")
	w.Write([]byte(q.svg()))
}
