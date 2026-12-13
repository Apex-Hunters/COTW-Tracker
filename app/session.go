package main

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"
)

// ---------- réglages ----------

type Settings struct {
	Linked        bool   `json:"linked"`
	SaveDir       string `json:"saveDir"`
	Lang          string `json:"lang"`          // "" = langue de Windows, sinon fr / en
	Summary       string `json:"summary"`       // auto / ask / never
	Weight        string `json:"weight"`        // kg / lb
	Dist          string `json:"dist"`          // m / yd
	Clock         string `json:"clock"`         // 24 / 12
	Theme         string `json:"theme"`         // couleur d'accent
	CompactAlpha  int    `json:"compactAlpha"`  // opacité du mode compact (40-100 %)
	CompactZoom   int    `json:"compactZoom"`   // taille du texte du mode compact (80-150 %)
	CompactTopOff bool   `json:"compactTopOff"` // mode compact pas au premier plan
	Autostart     bool   `json:"autostart"`     // démarrer avec Windows (zone de notification)
	OpenOnGameOff bool   `json:"openOnGameOff"` // ne pas ouvrir la fenêtre au lancement du jeu
	HotkeyOff     bool   `json:"hotkeyOff"`     // raccourci clavier global désactivé
	HotkeyMods    int    `json:"hotkeyMods"`    // 1 Alt, 2 Ctrl, 4 Maj
	HotkeyKey     int    `json:"hotkeyKey"`     // code de touche Windows (A-Z, 0-9, F1-F12)
	AutoUpdateOff bool   `json:"autoUpdateOff"` // ne pas chercher les mises à jour tout seul
	HotkeyV       int    `json:"hotkeyV"`       // version des règles du raccourci (2 = F10 par défaut)
	Overlay       string `json:"overlay"`       // affichage en jeu : compact / notif / both / none
	Look          string `json:"look"`          // apparence : classic / modern
	CompactPos    bool   `json:"compactPos"`    // position de la petite fenêtre mémorisée
	CompactX      int    `json:"compactX"`
	CompactY      int    `json:"compactY"`
	MpMode        string `json:"mpMode"`    // multijoueur : off / host / guest
	MpKey         string `json:"mpKey"`     // code de partage (hôte)
	MpJoin        string `json:"mpJoin"`    // code de l'hôte (invité)
	MpName        string `json:"mpName"`    // nom affiché aux amis (vide = pseudo Steam)
	MobileOn      bool   `json:"mobileOn"`  // page mobile (téléphone / tablette sur le Wi-Fi)
	MobileKey     string `json:"mobileKey"` // code de la page mobile (dans le QR code)
}

// Réglages modifiables depuis l'interface.
type PublicSettings struct {
	Lang         string `json:"lang"`
	Summary      string `json:"summary"`
	Weight       string `json:"weight"`
	Dist         string `json:"dist"`
	Clock        string `json:"clock"`
	Theme        string `json:"theme"`
	CompactAlpha int    `json:"compactAlpha"`
	CompactZoom  int    `json:"compactZoom"`
	CompactTop   bool   `json:"compactTop"`
	Autostart    bool   `json:"autostart"`
	OpenOnGame   bool   `json:"openOnGame"`
	CanAutostart bool   `json:"canAutostart"`
	Hotkey       bool   `json:"hotkey"`
	HotkeyMods   int    `json:"hotkeyMods"`
	HotkeyKey    int    `json:"hotkeyKey"`
	AutoUpdate   bool   `json:"autoUpdate"`
	Overlay      string `json:"overlay"`
	Look         string `json:"look"`
}

func (s *Settings) defaults() {
	if s.Summary == "" {
		s.Summary = "ask"
	}
	if s.Weight == "" {
		s.Weight = "kg"
	}
	if s.Dist == "" {
		s.Dist = "m"
	}
	if s.Clock == "" {
		s.Clock = "24"
	}
	if s.HotkeyV < 2 && s.HotkeyMods == 2|1 && s.HotkeyKey == 'T' {
		s.HotkeyMods, s.HotkeyKey = 0, 0x79 // l'ancien Ctrl + Alt + T par défaut devient F10
	}
	s.HotkeyV = 2
	if hotkeyProblem(s.HotkeyMods, s.HotkeyKey) != "" {
		s.HotkeyMods, s.HotkeyKey = 0, 0x79 // F10
	}
	if s.Theme == "" {
		s.Theme = "orange"
	}
	if s.CompactAlpha < 40 || s.CompactAlpha > 100 {
		s.CompactAlpha = 100
	}
	if s.CompactZoom < 80 || s.CompactZoom > 150 {
		s.CompactZoom = 100
	}
	if s.Overlay == "" {
		s.Overlay = "compact"
	}
	if s.Look == "" {
		s.Look = "classic"
	}
}

func (s Settings) Public() PublicSettings {
	return PublicSettings{s.Lang, s.Summary, s.Weight, s.Dist, s.Clock, s.Theme, s.CompactAlpha, s.CompactZoom,
		!s.CompactTopOff, s.Autostart, !s.OpenOnGameOff, canAutostart, !s.HotkeyOff, s.HotkeyMods, s.HotkeyKey, !s.AutoUpdateOff, s.Overlay, s.Look}
}

// Apply applique une modification venant de l'interface (valeurs contrôlées).
func (s *Settings) Apply(in map[string]interface{}) {
	str := func(k string, ok ...string) {
		if v, isS := in[k].(string); isS {
			for _, o := range ok {
				if v == o {
					switch k {
					case "lang":
						s.Lang = v
					case "summary":
						s.Summary = v
					case "weight":
						s.Weight = v
					case "dist":
						s.Dist = v
					case "clock":
						s.Clock = v
					case "theme":
						s.Theme = v
					case "overlay":
						s.Overlay = v
					case "look":
						s.Look = v
					}
				}
			}
		}
	}
	str("lang", "fr", "en")
	str("summary", "auto", "ask", "never")
	str("weight", "kg", "lb")
	str("dist", "m", "yd")
	str("clock", "24", "12")
	str("overlay", "compact", "notif", "both", "none")
	str("look", "classic", "modern")
	str("theme", "orange", "lichen", "acier", "cerf", "amethyste", "sarcelle", "sable", "argent")
	if v, ok := in["compactAlpha"].(float64); ok && v >= 40 && v <= 100 {
		s.CompactAlpha = int(v)
	}
	if v, ok := in["compactZoom"].(float64); ok && v >= 80 && v <= 150 {
		s.CompactZoom = int(v)
	}
	if v, ok := in["compactTop"].(bool); ok {
		s.CompactTopOff = !v
	}
	if v, ok := in["autostart"].(bool); ok && canAutostart {
		s.Autostart = v
	}
	if v, ok := in["openOnGame"].(bool); ok {
		s.OpenOnGameOff = !v
	}
	if v, ok := in["autoUpdate"].(bool); ok {
		s.AutoUpdateOff = !v
	}
	if v, ok := in["hotkey"].(bool); ok {
		s.HotkeyOff = !v
	}
	mods, okM := in["hotkeyMods"].(float64)
	key, okK := in["hotkeyKey"].(float64)
	if okM && okK && hotkeyProblem(int(mods), int(key)) == "" {
		s.HotkeyMods, s.HotkeyKey = int(mods), int(key)
	}
}

// Points d'accroche fournis par la fenêtre Windows (vides en test).
var (
	onSettings  func(Settings) // réglages modifiés
	onGameStart func()         // le jeu vient d'être lancé
	onShow      func()         // une 2e instance demande l'affichage
)

// setCompactPos mémorise la position de la petite fenêtre du mode compact.
func (mo *Monitor) setCompactPos(x, y int) {
	mo.mu.Lock()
	defer mo.mu.Unlock()
	if mo.settings.CompactPos && mo.settings.CompactX == x && mo.settings.CompactY == y {
		return
	}
	mo.settings.CompactPos, mo.settings.CompactX, mo.settings.CompactY = true, x, y
	mo.saveSettings()
}

func (mo *Monitor) saveSettings() {
	mo.settings.Linked, mo.settings.SaveDir = mo.linked, mo.saveDir
	writeJSON(filepath.Join(mo.dataDir, "settings.json"), mo.settings)
}

// ---------- sessions de chasse ----------

type SessKill struct {
	Record bool    `json:"record,omitempty"` // meilleur score jamais fait sur cette espèce
	T      int64   `json:"t"`
	Sp     string  `json:"sp"`
	Tier   string  `json:"tier"`
	Fur    string  `json:"fur"`
	Score  float64 `json:"score"`
	Res    *int    `json:"res"`
}

type SessWeapon struct {
	ID string `json:"id"`
	F  int    `json:"f"`
	M  int    `json:"m"`
	K  int    `json:"k"`
	O  int    `json:"o"`
}

type Session struct {
	ID       string       `json:"id"`
	Start    int64        `json:"start"` // ms
	End      int64        `json:"end"`
	LastSeen int64        `json:"lastSeen"`
	PID      uint32       `json:"pid"`
	Partial  bool         `json:"partial,omitempty"` // début inconnu (tracker lancé après le jeu)
	Reserves []int        `json:"reserves"`
	Kills    []SessKill   `json:"kills"`
	Weapons  []SessWeapon `json:"weapons"`
	Far      float64      `json:"far"`
	FarW     string       `json:"farW"`
	Party    []Player     `json:"party,omitempty"` // partie entre amis : soi + les autres joueurs
}

const (
	sessGrace   = 8 * 1000       // attente après la fermeture du jeu (dernières sauvegardes)
	sessMinDur  = 10 * 60 * 1000 // sessions ignorées : moins de 10 min ET aucun prélèvement
	sessMaxKeep = 1000
)

func (mo *Monitor) sessPath() string    { return filepath.Join(mo.dataDir, "sessions.json") }
func (mo *Monitor) sessCurPath() string { return filepath.Join(mo.dataDir, "session_en_cours.json") }

func (mo *Monitor) addReserve(r int) {
	if mo.sess == nil || r < 0 {
		return
	}
	for _, x := range mo.sess.Reserves {
		if x == r {
			return
		}
	}
	mo.sess.Reserves = append(mo.sess.Reserves, r)
	writeJSON(mo.sessCurPath(), mo.sess)
}

// checkGame est appelé toutes les ~2 s avec l'état du processus du jeu.
func (mo *Monitor) checkGame(running bool, pid uint32, started int64) {
	now := time.Now().UnixMilli()
	if running {
		mo.gameEnded = 0
		if mo.sess != nil && mo.sess.PID != pid {
			mo.finishSession(mo.sess.LastSeen) // autre lancement du jeu : on clôt l'ancien
		}
		if mo.sess == nil {
			s := &Session{PID: pid, Start: started}
			if s.Start <= 0 || s.Start > now {
				s.Start, s.Partial = now, true
			}
			s.ID = strconv.FormatInt(s.Start, 36)
			mo.sess = s
			mo.bump()
			if onGameStart != nil && !mo.settings.OpenOnGameOff {
				go onGameStart()
			}
		}
		save := now-mo.sess.LastSeen > 60*1000
		mo.sess.LastSeen = now
		mo.addReserve(mo.current)
		if save {
			writeJSON(mo.sessCurPath(), mo.sess)
		}
		return
	}
	if mo.sess == nil {
		return
	}
	if mo.gameEnded == 0 {
		mo.gameEnded = now
		mo.sess.LastSeen = now
		writeJSON(mo.sessCurPath(), mo.sess)
		mo.bump()
	}
	if now-mo.gameEnded >= sessGrace {
		mo.finishSession(mo.gameEnded)
		mo.mpOff("partie terminée")
	}
}

func (mo *Monitor) finishSession(end int64) {
	s := mo.sess
	mo.sess, mo.gameEnded = nil, 0
	os.Remove(mo.sessCurPath())
	if s == nil {
		return
	}
	s.End = end
	mo.fillSession(s)
	s.Party = mo.sessionParty(s)
	if s.End-s.Start < sessMinDur && len(s.Kills) == 0 && len(s.Party) == 0 {
		mo.bump()
		return
	}
	mo.sessions = append(mo.sessions, *s)
	if len(mo.sessions) > sessMaxKeep {
		mo.sessions = mo.sessions[len(mo.sessions)-sessMaxKeep:]
	}
	writeJSON(mo.sessPath(), mo.sessions)
	if mo.settings.Summary != "never" && time.Now().UnixMilli()-s.End < 12*3600*1000 {
		mo.pending = s.ID
	}
	mo.bump()
}

// fillSession calcule prélèvements et tirs entre le début et la fin de la session.
func (mo *Monitor) fillSession(s *Session) {
	from, to := s.Start-60*1000, s.End+sessGrace+60*1000
	s.Kills = nil
	for _, k := range mo.kills {
		if t := k.T * 1000; t >= from && t <= to {
			s.Kills = append(s.Kills, SessKill{T: k.T, Sp: k.Sp, Tier: k.Tier, Fur: k.Fur, Score: k.Score, Res: k.Res})
			if k.Res != nil {
				found := false
				for _, r := range s.Reserves {
					found = found || r == *k.Res
				}
				if !found && !k.Approx {
					s.Reserves = append(s.Reserves, *k.Res)
				}
			}
		}
	}
	sort.Slice(s.Kills, func(i, j int) bool { return s.Kills[i].T < s.Kills[j].T })
	mo.markRecords(s.Kills)
	agg := map[string]*SessWeapon{}
	s.Far, s.FarW = 0, ""
	for _, e := range mo.wstore.Events {
		if e.T < s.Start || e.T > to {
			continue
		}
		w := agg[e.W]
		if w == nil {
			w = &SessWeapon{ID: e.W}
			agg[e.W] = w
		}
		w.F += e.F
		w.M += e.M
		w.K += e.K
		w.O += e.O
		if e.Far > s.Far {
			s.Far, s.FarW = e.Far, e.W
		}
	}
	s.Weapons = nil
	for _, w := range agg {
		s.Weapons = append(s.Weapons, *w)
	}
	sort.Slice(s.Weapons, func(i, j int) bool {
		return s.Weapons[i].K > s.Weapons[j].K || (s.Weapons[i].K == s.Weapons[j].K && s.Weapons[i].F > s.Weapons[j].F)
	})
}

// Sessions renvoie l'historique (plus récente d'abord) et la session en cours.
type SessionsView struct {
	List    []Session         `json:"list"`
	Current *Session          `json:"current"`
	WNames  map[string]string `json:"wnames"`
}

func (mo *Monitor) Sessions() *SessionsView {
	v := &SessionsView{WNames: map[string]string{}}
	for i := len(mo.sessions) - 1; i >= 0; i-- {
		c := mo.sessions[i]
		c.Kills = append([]SessKill(nil), c.Kills...)
		mo.markRecords(c.Kills)
		v.List = append(v.List, c)
	}
	if mo.sess != nil {
		c := *mo.sess
		c.End = time.Now().UnixMilli()
		if mo.gameEnded > 0 {
			c.End = mo.gameEnded
		}
		mo.fillSession(&c)
		v.Current = &c
	}
	add := func(s *Session) {
		for _, w := range s.Weapons {
			v.WNames[w.ID] = weaponName(w.ID)
		}
	}
	for i := range v.List {
		add(&v.List[i])
	}
	if v.Current != nil {
		add(v.Current)
	}
	return v
}

// markRecords signale les prélèvements qui ont battu le meilleur score de leur espèce.
func (mo *Monitor) markRecords(list []SessKill) {
	for i := range list {
		k := &list[i]
		k.Record = false
		if !validScore(k.Score) {
			continue
		}
		best := 0.0 // meilleur score de l'espèce avant ce prélèvement
		for _, o := range mo.kills {
			if o.Sp == k.Sp && validScore(o.Score) && (o.T < k.T || (o.T == k.T && o.Score < k.Score)) && o.Score > best {
				best = o.Score
			}
		}
		k.Record = k.Score > best
	}
}

// hotkeyProblem dit pourquoi une combinaison est refusée ("" = acceptée).
// Touches seules permises (avec ou sans Ctrl/Alt/Maj) : F1-F12, Inser, Début, Fin, Pg préc, Pg suiv,
// Pause, Arrêt défil. Une lettre ou un chiffre demande deux touches parmi Ctrl/Alt/Maj
// (sinon la touche serait volée à toutes les applications). On écarte ce qui ferme quelque chose
// (Alt+F4, Ctrl+F4) et Ctrl+Alt + chiffre / E, qui servent à écrire @ # { [ € avec AltGr.
func hotkeyProblem(mods, key int) string {
	letter := key >= 'A' && key <= 'Z'
	digit := key >= '0' && key <= '9'
	fkey := key >= 0x70 && key <= 0x7B
	solo := fkey || (key >= 0x21 && key <= 0x24) || key == 0x2D || key == 0x13 || key == 0x91
	if !letter && !digit && !solo {
		return "key"
	}
	n := 0
	for _, b := range []int{1, 2, 4} {
		if mods&b != 0 {
			n++
		}
	}
	if mods&^7 != 0 || (n < 2 && !solo) {
		return "mods"
	}
	if key == 0x73 && mods&3 != 0 { // Alt+F4 ferme les fenêtres, Ctrl+F4 les onglets
		return "danger"
	}
	if mods&3 == 3 && mods&4 == 0 && (digit || key == 'E') {
		return "altgr"
	}
	return ""
}
