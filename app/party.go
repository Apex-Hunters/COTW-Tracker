package main

// Partie entre amis (multijoueur) : chaque tracker envoie un résumé de sa session en cours
// (nom, prélèvements, tirs) ; l'hôte les rassemble et renvoie ceux des autres.
// Sert à deux choses : afficher les bêtes abattues par les amis (fil + bulles) et le comparatif.

import (
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

type PKill struct {
	ID    string  `json:"id"`
	T     int64   `json:"t"` // secondes
	Sp    string  `json:"sp"`
	Fur   string  `json:"fur"`
	Tier  string  `json:"tier"`
	Score float64 `json:"score"`
	Res   *int    `json:"res"`
	Ago   *int64  `json:"ago,omitempty"` // il y a combien de secondes, selon l'horloge de l'expéditeur
}

type Player struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Host    bool    `json:"host,omitempty"`
	Me      bool    `json:"me,omitempty"`
	Playing bool    `json:"playing"`
	Start   int64   `json:"start"` // début de sa session (ms)
	Kills   []PKill `json:"kills"`
	Shots   int     `json:"shots"`
	Hits    int     `json:"hits"`
	Far     float64 `json:"far"`
	Downs   []int64 `json:"downs,omitempty"`   // bêtes à terre pas encore récupérées (ms)
	DownAgo []int64 `json:"downAgo,omitempty"` // les mêmes, il y a combien de ms (les horloges des PC peuvent différer)
	Ver     string  `json:"ver,omitempty"`     // version du tracker du joueur
	Seen    int64   `json:"seen"`              // dernier échange (ms, côté réception)
}

const (
	partyFresh   = 10 * 60 * 1000 // joueur affiché dans la partie s'il a été vu depuis moins de 10 min
	friendKillOK = 15 * 60        // bulle seulement pour une bête abattue il y a moins de 15 min
)

// ---------- nom du joueur ----------

var reStr = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"`)

// steamName lit le pseudo Steam lié au dossier de sauvegarde (son nom = numéro Steam).
func steamName(id string) string {
	b, err := readShared(filepath.Join(steamDir(), "config", "loginusers.vdf"))
	if err != nil || id == "" {
		return ""
	}
	i := bytes.Index(b, []byte(`"`+id+`"`))
	if i < 0 {
		return ""
	}
	blk := b[i:]
	if j := bytes.IndexByte(blk, '}'); j > 0 {
		blk = blk[:j]
	}
	toks := reStr.FindAllSubmatch(blk, -1)
	for n := 0; n+1 < len(toks); n++ {
		if strings.EqualFold(string(toks[n][1]), "PersonaName") {
			return strings.ReplaceAll(string(toks[n+1][1]), `\"`, `"`)
		}
	}
	return ""
}

func (mo *Monitor) playerID() string {
	if mo.saveDir != "" {
		return filepath.Base(mo.saveDir)
	}
	return "local"
}

// playerName : nom choisi dans l'onglet Multijoueur, sinon pseudo Steam (= nom dans le jeu).
func (mo *Monitor) playerName() string {
	if n := strings.TrimSpace(mo.settings.MpName); n != "" {
		return n
	}
	if time.Now().Unix()-mo.mp.steamAt > 60 {
		mo.mp.steamAt = time.Now().Unix()
		mo.mp.steamName = steamName(mo.playerID())
	}
	if mo.mp.steamName != "" {
		return mo.mp.steamName
	}
	return "Joueur"
}

// ---------- résumé de soi ----------

func sessShots(s *Session) (shots, hits int) {
	for _, w := range s.Weapons {
		shots += w.F
		hits += w.F - w.M
	}
	return shots, hits
}

// selfPlayer : résumé de la session en cours (appelé avec le verrou).
func (mo *Monitor) selfPlayer() Player {
	p := Player{ID: mo.playerID(), Name: mo.playerName(), Me: true, Kills: []PKill{}, Ver: AppVersion}
	now := time.Now().UnixMilli()
	for _, e := range mo.events {
		if e.Type == "down" && e.Kid == "down" && now-e.T < 3600*1000 {
			p.Downs = append(p.Downs, e.T)
			p.DownAgo = append(p.DownAgo, now-e.T)
		}
	}
	if mo.sess == nil {
		return p
	}
	c := *mo.sess
	c.Reserves = append([]int(nil), c.Reserves...)
	c.End = time.Now().UnixMilli()
	if mo.gameEnded > 0 {
		c.End = mo.gameEnded
	}
	mo.fillSession(&c)
	p.Playing, p.Start, p.Far = mo.gameEnded == 0, c.Start, c.Far
	p.Shots, p.Hits = sessShots(&c)
	from := c.Start - 60*1000
	for _, k := range mo.kills {
		at := k.T * 1000
		if k.Seen > 0 {
			at = k.Seen
		}
		if at >= from {
			ago := (now - at) / 1000
			if ago < 0 {
				ago = 0
			}
			p.Kills = append(p.Kills, PKill{ID: k.ID, T: k.T, Sp: k.Sp, Fur: k.Fur, Tier: k.Tier, Score: k.Score, Res: k.Res, Ago: &ago})
		}
	}
	return p
}

// sessionParty : comparatif gardé avec la session terminée (soi + amis vus pendant la session).
func (mo *Monitor) sessionParty(s *Session) []Player {
	var others []Player
	for _, p := range mo.mp.party {
		if p.Seen >= s.Start {
			others = append(others, *p)
		}
	}
	if len(others) == 0 {
		return nil
	}
	me := Player{ID: mo.playerID(), Name: mo.playerName(), Me: true, Start: s.Start, Far: s.Far, Kills: []PKill{}}
	me.Shots, me.Hits = sessShots(s)
	for _, k := range s.Kills {
		me.Kills = append(me.Kills, PKill{T: k.T, Sp: k.Sp, Fur: k.Fur, Tier: k.Tier, Score: k.Score, Res: k.Res})
	}
	sort.Slice(others, func(i, j int) bool { return others[i].Name < others[j].Name })
	return append([]Player{me}, others...)
}

// ---------- réception des autres joueurs ----------

// mergePlayers enregistre les résumés reçus et signale les bêtes abattues par les amis (appelé avec le verrou).
func (mo *Monitor) mergePlayers(list []Player) {
	if mo.mp.party == nil {
		mo.mp.party = map[string]*Player{}
		mo.mp.seenKill = map[string]bool{}
	}
	me, now := mo.playerID(), time.Now().UnixMilli()
	changed := false
	for i := range list {
		p := list[i]
		if p.ID == "" || p.ID == me {
			continue
		}
		p.Me, p.Seen = false, now
		if len(p.Name) > 40 {
			p.Name = p.Name[:40]
		}
		if old := mo.mp.party[p.ID]; old == nil || len(old.Kills) != len(p.Kills) || old.Name != p.Name {
			changed = true
		}
		mo.mp.party[p.ID] = &p
		for i, d := range p.Downs { // bête à terre chez un ami : ligne tout de suite
			key := p.ID + "|d|" + fmt.Sprint(d)
			at := d // sur l'horloge de ce PC
			if len(p.DownAgo) == len(p.Downs) {
				at = now - p.DownAgo[i]
			}
			if mo.mp.seenKill[key] || now-at > friendKillOK*1000 || mo.current < 0 {
				continue
			}
			mo.mp.seenKill[key] = true
			diag("multi : bête à terre de %s (il y a %d s)", p.Name, (now-at)/1000)
			mo.insertEvent(Event{T: at, Res: mo.current, Type: "down", Kid: "fd:" + p.ID, Who: p.Name})
			mo.mergeDownGone()
			writeJSON(filepath.Join(mo.dataDir, "events.json"), mo.events)
			changed = true
		}
		for _, k := range p.Kills {
			key := p.ID + "|" + k.ID
			if k.ID == "" || mo.mp.seenKill[key] {
				continue
			}
			mo.mp.seenKill[key] = true
			at := k.T * 1000 // sur l'horloge de ce PC
			if k.Ago != nil {
				at = now - *k.Ago*1000
			}
			if now-at < friendKillOK*1000 {
				diag("multi : prélèvement de %s : %s %.1f (il y a %d s)", p.Name, k.Sp, k.Score, (now-at)/1000)
				mo.friendKill(p.Name, p.ID, k, at)
				changed = true
			}
		}
	}
	// on oublie les joueurs partis depuis longtemps (sauf ceux de la session en cours)
	keep := now - partyFresh
	if mo.sess != nil && mo.sess.Start < keep {
		keep = mo.sess.Start
	}
	for id, p := range mo.mp.party {
		if p.Seen < keep {
			delete(mo.mp.party, id)
			changed = true
		}
	}
	if changed {
		mo.bump()
	}
}

func medalOfTier(t string) string {
	switch t {
	case "greatone":
		return "go"
	case "none":
		return ""
	}
	return t
}

func furRarity(sp, label string) int {
	s := GD.Species[sp]
	if s == nil {
		return 0
	}
	for _, l := range s.Furs {
		for _, f := range l {
			if strings.EqualFold(f.Label, label) || strings.EqualFold(f.Key, label) {
				return f.R
			}
		}
	}
	return 0
}

// friendKill : une bête abattue par un ami. Si sa disparition est déjà dans le fil, la ligne devient
// « Abattu · <nom> » ; sinon une ligne est ajoutée.
func (mo *Monitor) friendKill(name, pid string, k PKill, kt int64) {
	for _, e := range mo.events {
		if e.Kid == "f:"+k.ID {
			return // déjà dans le fil (par ex. après un redémarrage du tracker)
		}
	}
	// En multi, le journal de l'invité peut garder la réserve de sa partie solo : la bête a été abattue
	// sur la réserve de la partie, celle que suit ce tracker.
	res := mo.current
	if res < 0 && k.Res != nil {
		res = *k.Res
	}
	best, bestD := -1, int64(1<<62)
	for i := range mo.events {
		e := &mo.events[i]
		if e.Res != res || e.Sp != k.Sp || !(e.Type == "gone" || (e.Type == "harvest" && e.Kid == "shot")) {
			continue
		}
		if e.T > kt+2*60*1000 || kt-e.T > 2*3600*1000 {
			continue
		}
		if k.Fur != "" && e.Fur != "" && !strings.EqualFold(k.Fur, e.Fur) {
			continue
		}
		if e.TR > 0 && (k.Score > e.TR*1.02 || k.Score < e.TR*0.85) {
			continue
		}
		d := kt - e.T
		if d < 0 {
			d = -d
		}
		if d < bestD {
			best, bestD = i, d
		}
	}
	down := mo.findDown("fd:"+pid, kt, k.Sp)
	if best >= 0 {
		e := &mo.events[best]
		e.Type, e.Kid, e.Who = "harvest", "f:"+k.ID, name
		if m := medalOfTier(k.Tier); m != "" {
			e.Medal = m
		}
		if down >= 0 {
			mo.events = append(mo.events[:down], mo.events[down+1:]...)
		}
	} else if down >= 0 { // sa « Bête à terre » reçoit l'espèce, le TR et la fourrure
		fillFromKill(&mo.events[down], Kill{Sp: k.Sp, Score: k.Score, Fur: k.Fur, Tier: k.Tier}, "f:"+k.ID)
		mo.events[down].Who = name
	} else {
		mo.insertEvent(Event{T: kt, Res: res, Sp: k.Sp, Type: "harvest", TR: k.Score, Medal: medalOfTier(k.Tier), Fur: k.Fur,
			R: furRarity(k.Sp, k.Fur), Kid: "f:" + k.ID, Who: name})
	}
	writeJSON(filepath.Join(mo.dataDir, "events.json"), mo.events)
}

// partyList : soi + les amis vus récemment (pour l'interface).
func (mo *Monitor) partyOthers() []Player {
	now := time.Now().UnixMilli()
	var others []Player
	for _, p := range mo.mp.party {
		if now-p.Seen < partyFresh || (mo.sess != nil && p.Seen >= mo.sess.Start) {
			others = append(others, *p)
		}
	}
	sort.Slice(others, func(i, j int) bool { return others[i].Name < others[j].Name })
	return others
}

// partyList : soi + les amis vus récemment (pour l'interface).
func (mo *Monitor) partyList() []Player {
	return append([]Player{mo.selfPlayer()}, mo.partyOthers()...)
}

func (mo *Monitor) partyCount() int {
	if mo.settings.MpMode == "" || mo.settings.MpMode == "off" {
		return 0
	}
	return len(mo.partyOthers())
}

// ---------- échanges ----------

// serveSync (hôte) : reçoit le résumé d'un invité, renvoie celui de l'hôte et des autres invités.
func (mo *Monitor) serveSync(w http.ResponseWriter, r *http.Request) {
	defer catchPanic("sync")
	if !allowedPeer(r.RemoteAddr) || r.Method != http.MethodPost {
		http.Error(w, "", http.StatusForbidden)
		return
	}
	var in struct {
		K  string `json:"k"`
		Me Player `json:"me"`
	}
	if json.NewDecoder(io.LimitReader(r.Body, 512<<10)).Decode(&in) != nil {
		http.Error(w, "", http.StatusBadRequest)
		return
	}
	var b []byte
	ok := false
	mo.safe("sync", func() {
		if mo.settings.MpKey == "" || subtle.ConstantTimeCompare([]byte(strings.ToUpper(in.K)), []byte(mo.settings.MpKey)) != 1 {
			return
		}
		ok = true
		in.Me.Host = false
		mo.mergePlayers([]Player{in.Me})
		out := []Player{}
		for _, p := range mo.partyList() {
			if p.ID == in.Me.ID {
				continue
			}
			if p.Me {
				p.Me, p.Host = false, true
			}
			out = append(out, p)
		}
		b, _ = json.Marshal(map[string]interface{}{"players": out})
	})
	if !ok {
		http.Error(w, "code", http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(b)
}

// guestSync (invité) : envoie son résumé à l'hôte et récupère les autres joueurs.
func (mo *Monitor) guestSync(c *http.Client, addr, key string) {
	var body []byte
	mo.safe("sync", func() {
		body, _ = json.Marshal(map[string]interface{}{"k": key, "me": mo.selfPlayer()})
	})
	resp, err := c.Post("http://"+addr+"/cotw/sync", "application/json", bytes.NewReader(body))
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return // hôte en ancienne version : pas de partie partagée
	}
	var out struct {
		Players []Player `json:"players"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&out) != nil {
		return
	}
	mo.safe("sync", func() {
		if mo.settings.MpMode == "guest" {
			mo.mergePlayers(out.Players)
		}
	})
}

func (mo *Monitor) handleParty(w http.ResponseWriter, r *http.Request) {
	b := []byte(`{"players":[]}`)
	mo.safe("partie", func() { b, _ = json.Marshal(map[string]interface{}{"players": mo.partyList(), "ver": AppVersion}) })
	w.Header().Set("Content-Type", "application/json")
	w.Write(b)
}
