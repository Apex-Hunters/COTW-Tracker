package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// ---------- modèles envoyés à l'interface ----------

type Animal struct {
	G     string  `json:"g"` // m / f
	Lvl   int     `json:"lvl"`
	W     float64 `json:"w"`
	TR    float64 `json:"tr"`
	Medal string  `json:"medal"`
	Fur   string  `json:"fur"`
	R     int     `json:"r"`
	GO    bool    `json:"go"`
}

type Group struct {
	Animals []Animal `json:"animals"`
	Best    float64  `json:"best"`
}

type Slot struct {
	S float64 `json:"s"`
	E float64 `json:"e"`
	T int     `json:"t"`
}

type FurStat struct {
	Label string  `json:"label"`
	P     float64 `json:"p"`
	R     int     `json:"r"`
	N     int     `json:"n"`
}

type SpeciesView struct {
	Key      string               `json:"key"`
	Name     string               `json:"name"`
	Cls      int                  `json:"cls"`
	Levels   int                  `json:"levels"`
	M        int                  `json:"m"`
	F        int                  `json:"f"`
	Dia      int                  `json:"dia"`
	GO       int                  `json:"go"`
	Rare     int                  `json:"rare"`
	VRare    int                  `json:"vrare"`
	Gold     int                  `json:"gold"`
	HasGO    bool                 `json:"hasGO"`
	Furs     map[string][]FurStat `json:"furs"`
	Schedule []Slot               `json:"schedule"`
	Zones    int                  `json:"zones"`
	Groups   []Group              `json:"groups"`
	Kills    int                  `json:"kills"`
}

type Event struct {
	T     int64   `json:"t"` // ms
	Res   int     `json:"res"`
	Sp    string  `json:"sp"`
	Type  string  `json:"type"` // spawn / gone / harvest
	G     string  `json:"g"`
	Lvl   int     `json:"lvl"`
	W     float64 `json:"w"`
	TR    float64 `json:"tr"`
	Medal string  `json:"medal"`
	Fur   string  `json:"fur"`
	R     int     `json:"r"`
	Kid   string  `json:"kid,omitempty"` // prélèvement associé ("shot" = tir détecté, pas encore récupéré)
	Who   string  `json:"who,omitempty"` // multijoueur : bête abattue par un ami (son nom)
}

type shot struct{ at, created int64 }

type Kill struct {
	ID     string  `json:"id"`
	T      int64   `json:"t"` // secondes
	Sp     string  `json:"sp"`
	G      string  `json:"g,omitempty"`
	Fur    string  `json:"fur"`
	Tier   string  `json:"tier"`
	Score  float64 `json:"score"`
	W      float64 `json:"w,omitempty"`
	Res    *int    `json:"res"`
	Approx bool    `json:"approx,omitempty"`
	Src    string  `json:"src"`
	Seen   int64   `json:"seen,omitempty"` // vu apparaître pendant que le tracker tournait (ms, horloge du PC)
}

type View struct {
	Version     int64             `json:"version"`
	SaveDir     string            `json:"saveDir"`
	Status      string            `json:"status"`
	File        string            `json:"file"`
	FileTime    int64             `json:"fileTime"`
	Reserve     int               `json:"reserve"`
	Current     int               `json:"current"`
	ReserveKey  string            `json:"reserveKey"`
	Unknown     bool              `json:"unknown,omitempty"` // réserve du jeu pas encore prise en charge (nouveau DLC)
	ReserveName string            `json:"reserveName"`
	HasPop      bool              `json:"hasPop"`
	GameTime    float64           `json:"gameTime"`
	Streak      int               `json:"streak"`
	Unharvested int               `json:"unharvested"`
	Total       int               `json:"total"`
	Dia         int               `json:"dia"`
	GO          int               `json:"go"`
	Rare        int               `json:"rare"`
	VRare       int               `json:"vrare"`
	Species     []*SpeciesView    `json:"species"`
	Events      []Event           `json:"events"`
	Kills       []Kill            `json:"kills"`
	KillCount   int               `json:"killCount"`
	KillToday   int               `json:"killToday"`
	KillTiers   map[string]int    `json:"killTiers"`
	Reserves    []ReserveItem     `json:"reserves"`
	Names       map[string]string `json:"names"`
	Playing     bool              `json:"playing"`
	SessStart   int64             `json:"sessStart"`
	Pending     string            `json:"pending"`
	Records     map[string]Record `json:"records"`
	Mp          MpView            `json:"mp"`
}

// Record : meilleur prélèvement d'une espèce.
type Record struct {
	Score float64 `json:"score"`
	Tier  string  `json:"tier"`
	Fur   string  `json:"fur"`
	T     int64   `json:"t"`
}

type ReserveItem struct {
	Idx  int    `json:"idx"`
	Key  string `json:"key"`
	Name string `json:"name"`
}

// ---------- moniteur ----------

type fileStamp struct {
	mod  int64
	size int64
}

type Monitor struct {
	mu          sync.Mutex
	dataDir     string
	saveDir     string
	status      string
	stamps      map[string]fileStamp
	current     int
	view        int // réserve affichée (-1 = suivre)
	pops        map[int]map[string]interface{}
	popTime     map[int]int64
	baseline    map[int]map[string]int
	animalsInfo map[int]map[string]Event
	gameTime    float64
	streak      int
	unharvested int
	unhKnown    bool
	shots       []shot         // tirs détectés (hausse de « non récupérés ») pas encore rattachés
	zones       map[string]int // espèce -> zones découvertes (réserve actuelle)
	events      []Event
	kills       []Kill
	knownKill   map[string]bool
	logPrimed   bool // journal de chasse déjà lu une fois depuis le lancement
	linked      bool
	version     int64
	subs        map[chan int64]bool
	cache       map[int]*View
	wstore      weaponStore
	settings    Settings
	sess        *Session  // session de jeu en cours
	gameEnded   int64     // jeu fermé à (ms), en attente de clôture
	sessions    []Session // historique
	pending     string    // résumé à proposer
	mp          mpState   // partage multijoueur
	mob         mobState  // page mobile
}

func NewMonitor() *Monitor {
	cfg, _ := os.UserConfigDir()
	dd := filepath.Join(cfg, "COTW Tracker")
	os.MkdirAll(dd, 0o755)
	setupCrashLog(dd)
	mo := &Monitor{dataDir: dd, stamps: map[string]fileStamp{}, current: -1, view: -1,
		pops: map[int]map[string]interface{}{}, popTime: map[int]int64{}, baseline: map[int]map[string]int{},
		animalsInfo: map[int]map[string]Event{}, zones: map[string]int{}, knownKill: map[string]bool{},
		subs: map[chan int64]bool{}, cache: map[int]*View{}}
	mo.load()
	if mo.settings.MpMode != "off" && mo.settings.MpMode != "" {
		mo.settings.MpMode = "off" // le multi démarre toujours sur Off
		mo.saveSettings()
	}
	mo.applyMp()
	mo.applyMobile()
	return mo
}

func (mo *Monitor) load() {
	readJSON(filepath.Join(mo.dataDir, "kills.json"), &mo.kills)
	readJSON(filepath.Join(mo.dataDir, "events.json"), &mo.events)
	readJSON(mo.weaponsPath(), &mo.wstore)
	readJSON(filepath.Join(mo.dataDir, "settings.json"), &mo.settings)
	mo.settings.defaults()
	mo.linked = mo.settings.Linked
	mo.saveDir = mo.settings.SaveDir
	readJSON(mo.sessPath(), &mo.sessions)
	var cur Session
	if readJSON(mo.sessCurPath(), &cur) == nil && cur.Start > 0 {
		mo.sess = &cur // reprise (le tracker avait été fermé pendant la partie)
	}
	for _, k := range mo.kills {
		mo.knownKill[k.ID] = true
	}
	if mo.reconcile() {
		writeJSON(filepath.Join(mo.dataDir, "events.json"), mo.events)
	}
	// Import automatique de l'historique COTW Companion posé à côté de l'exe
	if len(mo.kills) == 0 {
		if exe, err := os.Executable(); err == nil {
			p := filepath.Join(filepath.Dir(exe), "import_COTW_Companion.json")
			var imp struct{ Kills []Kill }
			if readJSON(p, &imp) == nil {
				mo.importKills(imp.Kills)
			}
		}
	}
}

func readJSON(p string, v interface{}) error {
	b, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func writeJSON(p string, v interface{}) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	tmp := p + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		os.Rename(tmp, p)
	}
}

func (mo *Monitor) importKills(list []Kill) int {
	n := 0
	for _, k := range list {
		if k.ID == "" || k.Sp == "" || mo.knownKill[k.ID] {
			continue
		}
		mo.kills = append(mo.kills, k)
		mo.knownKill[k.ID] = true
		n++
	}
	sort.Slice(mo.kills, func(i, j int) bool { return mo.kills[i].T > mo.kills[j].T })
	writeJSON(filepath.Join(mo.dataDir, "kills.json"), mo.kills)
	return n
}

// --- recherche du dossier de sauvegarde ---
func findSaveDir() string {
	home, _ := os.UserHomeDir()
	roots := []string{}
	for _, docs := range []string{
		filepath.Join(home, "Documents"),
		filepath.Join(home, "OneDrive", "Documents"),
		filepath.Join(home, "OneDrive", "Documents"),
		filepath.Join(home, "OneDrive", "Dokumente"),
		filepath.Join(home, "OneDrive", "Mes documents"),
	} {
		roots = append(roots, filepath.Join(docs, "Avalanche Studios", "COTW", "Saves"))
	}
	best, bestT := "", int64(0)
	for _, r := range roots {
		ents, err := os.ReadDir(r)
		if err != nil {
			continue
		}
		for _, e := range ents {
			if !e.IsDir() {
				continue
			}
			st, err := os.Stat(filepath.Join(r, e.Name(), "reserveworlddata_adf"))
			if err == nil && st.ModTime().UnixMilli() > bestT {
				best, bestT = filepath.Join(r, e.Name()), st.ModTime().UnixMilli()
			}
		}
	}
	return best
}

// changed lit un fichier s'il a changé depuis la dernière lecture réussie.
func (mo *Monitor) changed(name string) ([]byte, int64, bool) {
	p := filepath.Join(mo.saveDir, name)
	st, err := os.Stat(p)
	if err != nil {
		return nil, 0, false
	}
	s := fileStamp{st.ModTime().UnixMilli(), st.Size()}
	if mo.stamps[name] == s {
		return nil, 0, false
	}
	b, err := readShared(p)
	if err != nil || int64(len(b)) != s.size {
		return nil, 0, false // fichier en cours d'écriture : on réessaie au tour suivant
	}
	return b, s.mod, true
}

func (mo *Monitor) markRead(name string, mod int64, size int) {
	mo.stamps[name] = fileStamp{mod, int64(size)}
}

func (mo *Monitor) Run() {
	go mo.guestLoop()
	lastFind := time.Time{}
	lastProc := time.Time{}
	for {
		if time.Since(lastProc) > 2*time.Second {
			lastProc = time.Now()
			run, pid, st := gameProc()
			mo.safe("jeu", func() { mo.checkGame(run, pid, st) })
		}
		mo.safe("lecture", func() { mo.step(&lastFind) })
		time.Sleep(400 * time.Millisecond)
	}
}

// step : un tour de surveillance des sauvegardes (appelé avec le verrou).
func (mo *Monitor) step(lastFind *time.Time) {
	if mo.saveDir == "" || !exists(filepath.Join(mo.saveDir, "reserveworlddata_adf")) {
		if time.Since(*lastFind) > 5*time.Second {
			*lastFind = time.Now()
			mo.saveDir = findSaveDir()
			if mo.saveDir == "" {
				mo.status = "Dossier de sauvegarde introuvable"
				mo.bump()
			}
		}
	}
	if mo.saveDir != "" {
		mo.tick()
	}
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func (mo *Monitor) tick() {
	dirty := false
	// Invité connecté à l'hôte : la réserve et la population viennent de l'hôte (multi.go).
	remote := mo.remoteActive()
	if b, mod, ok := mo.changed("reserveworlddata_adf"); ok && !remote {
		if d, err := ReadSave(b); err == nil {
			mo.markRead("reserveworlddata_adf", mod, len(b))
			if r := int(num(first(d)["Reserve"])); r != mo.current {
				diag("réserve actuelle : %d -> %d", mo.current, r)
				mo.current = r
				mo.stamps["found_need_zones_adf"] = fileStamp{}
				dirty = true
			}
		}
	}
	if mo.current >= 0 && !remote {
		name := "animal_population_" + itoa(mo.current)
		if b, mod, ok := mo.changed(name); ok {
			if d, err := ReadSave(b); err == nil {
				mo.markRead(name, mod, len(b))
				mo.keepPopRaw(mo.current, b, mod)
				mo.ingestPopulation(mo.current, first(d), mod)
				dirty = true
			}
		}
	}
	if b, mod, ok := mo.changed("playerinformation_adf"); ok {
		if d, err := ReadSave(b); err == nil {
			mo.markRead("playerinformation_adf", mod, len(b))
			r := first(d)
			mo.gameTime = num(r["TimeOfDay"])
			mo.streak = int(num(r["AnimalHarvestStreak"]))
			u := int(num(r["NumUnharvestedAnimals"]))
			prev := mo.unharvested
			if u != prev || !mo.unhKnown {
				diag("non récupérés : %d -> %d (réserve %d)", prev, u, mo.current)
			}
			if !mo.unhKnown {
				prev = 0 // au démarrage : animaux déjà tirés mais pas encore récupérés
			}
			// une hausse de « non récupérés » = une bête vient d'être abattue (le jeu n'écrit l'espèce
			// qu'à la récupération) : ligne « Bête à terre » tout de suite, complétée à la récupération
			if u > prev && mo.unhKnown && mo.current >= 0 {
				for i := 0; i < u-prev && i < 5; i++ {
					mo.insertEvent(Event{T: time.Now().UnixMilli(), Res: mo.current, Type: "down", Kid: "down"})
				}
				mo.mergeDownGone() // la disparition est peut-être déjà dans le fil
				writeJSON(filepath.Join(mo.dataDir, "events.json"), mo.events)
			}
			mo.unharvested, mo.unhKnown = u, true
			dirty = true
		}
	}
	if b, mod, ok := mo.changed("hunting_log_adf"); ok {
		if d, err := ReadSave(b); err == nil {
			mo.markRead("hunting_log_adf", mod, len(b))
			if mo.ingestLog(first(d)) {
				dirty = true
			}
		}
	}
	if b, mod, ok := mo.changed("thp_player_profile_adf"); ok {
		if d, err := ReadSave(b); err == nil {
			mo.markRead("thp_player_profile_adf", mod, len(b))
			mo.ingestProfile(first(d), mod)
		}
	}
	if b, mod, ok := mo.changed("found_need_zones_adf"); ok {
		if d, err := ReadSave(b); err == nil {
			mo.markRead("found_need_zones_adf", mod, len(b))
			mo.ingestZones(first(d))
			dirty = true
		}
	}
	mo.status = "Suivi en direct"
	if dirty {
		mo.bump()
	}
}

func (mo *Monitor) bump() {
	mo.version++
	mo.cache = map[int]*View{}
	for c := range mo.subs {
		select {
		case c <- mo.version:
		default:
		}
	}
}

func animalKey(pop string, a map[string]interface{}) string {
	return fmt.Sprintf("%s:%d:%d:%.3f:%.3f", pop, uint32(num(a["VisualVariationSeed"])), int(num(a["Gender"])), num(a["Weight"]), num(a["Score"]))
}

func describe(res int, sp string, s *Species, a map[string]interface{}) Event {
	male := num(a["Gender"]) == 1
	great := num(m(a["FeatureModifiers"])["Flags"]) == 1
	gk := map[bool]string{true: "male", false: "female"}[male]
	if great {
		gk = "great_one_" + gk
	}
	e := Event{Res: res, Sp: sp, G: map[bool]string{true: "m", false: "f"}[male], W: num(a["Weight"]), TR: num(a["Score"])}
	e.Lvl = levelFor(s, e.W, great)
	e.Medal = medalFor(s, e.TR, great)
	if f := furForSeed(s, gk, uint32(num(a["VisualVariationSeed"]))); f != nil {
		e.Fur, e.R = f.Label, f.R
	}
	return e
}

func (mo *Monitor) ingestPopulation(res int, root map[string]interface{}, mod int64) {
	mo.pops[res] = root
	mo.popTime[res] = mod
	nodes := GD.PopNodes[itoa(res)]
	cur := map[string]int{}
	info := map[string]Event{}
	for _, pv := range arr(root["Populations"]) {
		P := m(pv)
		hid := fmt.Sprintf("%d", uint32(num(P["NameHashId"])))
		key := nodes[hid]
		s := GD.Species[key]
		if s == nil {
			continue
		}
		for _, gv := range arr(P["Groups"]) {
			for _, av := range arr(m(gv)["Animals"]) {
				a := m(av)
				k := animalKey(key, a)
				cur[k]++
				if _, ok := info[k]; !ok {
					info[k] = describe(res, key, s, a)
				}
			}
		}
	}
	prev, had := mo.baseline[res]
	if had {
		now := time.Now().UnixMilli()
		var evs []Event
		for k, n := range cur {
			for i := prev[k]; i < n; i++ {
				e := info[k]
				e.T, e.Type = now, "spawn"
				evs = append(evs, e)
			}
		}
		for k, n := range prev {
			for i := cur[k]; i < n; i++ {
				e := mo.animalsInfo[res][k]
				e.T, e.Type = now, "gone"
				evs = append(evs, e)
			}
		}
		// Si tout a changé d'un coup (repopulation complète), on ne noie pas le fil
		if len(evs) > 0 && len(evs) < 400 {
			sort.Slice(evs, func(i, j int) bool { return evs[i].Type < evs[j].Type })
			mo.events = append(mo.events, evs...)
			if len(mo.events) > 3000 {
				mo.events = mo.events[len(mo.events)-3000:]
			}
			mo.matchShots()
			mo.reconcile()
			writeJSON(filepath.Join(mo.dataDir, "events.json"), mo.events)
		}
	}
	mo.baseline[res] = cur
	mo.animalsInfo[res] = info
}

// Un tir détecté (hausse de « non récupérés ») est rattaché à l'animal disparu le plus proche dans le temps.
func (mo *Monitor) matchShots() {
	now := time.Now().UnixMilli()
	var keep []shot
	for _, st := range mo.shots {
		if now-st.created > 5*60*1000 {
			continue // trop vieux, abandonné
		}
		best, bestD := -1, int64(4*60*1000)
		for i := len(mo.events) - 1; i >= 0 && i > len(mo.events)-300; i-- {
			e := mo.events[i]
			if e.Type != "gone" || e.Res != mo.current {
				continue
			}
			d := e.T - st.at
			if d < 0 {
				d = -d
			}
			if d < bestD {
				best, bestD = i, d
			}
		}
		if best >= 0 {
			mo.events[best].Type, mo.events[best].Kid = "harvest", "shot"
		} else {
			keep = append(keep, st)
		}
	}
	mo.shots = keep
}

// reconcile associe chaque prélèvement du journal de chasse à une ligne du fil :
// 1. l'animal disparu correspondant (le score récolté est un peu inférieur au score « vivant ») ;
// 2. sinon une « Bête à terre » encore sans espèce ;
// 3. sinon, pour un prélèvement récent, une nouvelle ligne (en multi la population ne bouge souvent pas).
func (mo *Monitor) reconcile() bool {
	changed := false
	used := map[string]bool{}
	for _, e := range mo.events {
		if e.Kid != "" && e.Kid != "shot" && e.Kid != "down" {
			used[e.Kid] = true
		}
	}
	for _, k := range mo.kills {
		if k.Src != "game" || used[k.ID] {
			continue
		}
		// Heure du prélèvement sur l'horloge de ce PC : celle où le tracker l'a vu apparaître.
		// L'heure écrite par le jeu peut ne pas correspondre à l'horloge du PC (décalage, fuseau) :
		// on ne s'en sert que pour les prélèvements déjà là au lancement.
		kt := k.T * 1000
		if k.Seen > 0 {
			kt = k.Seen
		}
		best, bestD := -1, int64(1<<62)
		for i := range mo.events {
			e := &mo.events[i]
			if e.Sp != k.Sp || (e.Type != "gone" && !(e.Type == "harvest" && e.Kid == "shot")) {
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
		down := mo.findDown("down", kt, k.Sp)
		fresh := time.Now().Unix()-k.T < 15*60
		if k.Seen > 0 {
			fresh = time.Now().UnixMilli()-k.Seen < 15*60*1000
		}
		switch {
		case best >= 0:
			diag("fil : %s %.1f relié à une disparition", k.Sp, k.Score)
			mo.events[best].Type, mo.events[best].Kid = "harvest", k.ID
			if down >= 0 { // la « Bête à terre » de cet animal n'a plus lieu d'être
				mo.events = append(mo.events[:down], mo.events[down+1:]...)
			}
		case down >= 0:
			diag("fil : %s %.1f complète une bête à terre", k.Sp, k.Score)
			fillFromKill(&mo.events[down], k, k.ID)
		case fresh:
			res := mo.current
			if k.Res != nil {
				res = *k.Res
			}
			if mo.remoteActive() || res < 0 {
				res = mo.current // invité : la partie se joue sur la réserve de l'hôte
			}
			if res < 0 {
				diag("fil : %s %.1f ignoré, réserve inconnue", k.Sp, k.Score)
				continue
			}
			diag("fil : %s %.1f ajouté (réserve %d)", k.Sp, k.Score, res)
			ev := Event{T: kt, Res: res}
			fillFromKill(&ev, k, k.ID)
			mo.insertEvent(ev)
		default:
			if k.Seen > 0 {
				diag("fil : %s %.1f non affiché (vu il y a %d s)", k.Sp, k.Score, (time.Now().UnixMilli()-k.Seen)/1000)
			}
			continue
		}
		used[k.ID] = true
		changed = true
	}
	if mo.mergeGone() {
		changed = true
	}
	if mo.mergeDownGone() {
		changed = true
	}
	return changed
}

// mergeDownGone : une « Bête à terre » encore sans espèce et la disparition d'un animal de la même
// réserve quelques secondes plus tard (ou un peu avant) = la même bête. On fusionne les deux lignes :
// la ligne « À terre » prend l'espèce, le niveau, le sexe, le poids, le TR et la fourrure, et le
// « Disparu » en double est retiré. La récupération complétera ensuite la ligne (findDown).
const downGoneBefore, downGoneAfter = 60 * 1000, 3 * 60 * 1000

func (mo *Monitor) mergeDownGone() bool {
	changed := false
	for i := 0; i < len(mo.events); i++ {
		d := mo.events[i]
		if d.Type != "down" || d.Sp != "" {
			continue
		}
		best, bestD := -1, int64(1<<62)
		for j := range mo.events {
			g := mo.events[j]
			if g.Type != "gone" || g.Res != d.Res || g.Sp == "" {
				continue
			}
			if g.T < d.T-downGoneBefore || g.T > d.T+downGoneAfter {
				continue
			}
			dt := g.T - d.T
			if dt < 0 {
				dt = -dt
			}
			if dt < bestD {
				best, bestD = j, dt
			}
		}
		if best < 0 {
			continue
		}
		g := mo.events[best]
		diag("fil : bête à terre fusionnée avec la disparition %s %.1f (%d s d'écart)", g.Sp, g.TR, bestD/1000)
		e := &mo.events[i]
		e.Sp, e.Lvl, e.G, e.W, e.TR, e.Fur, e.R, e.Medal = g.Sp, g.Lvl, g.G, g.W, g.TR, g.Fur, g.R, g.Medal
		mo.events = append(mo.events[:best], mo.events[best+1:]...)
		if best < i {
			i--
		}
		changed = true
	}
	return changed
}

// mergeGone : quand la population finit par montrer la disparition d'une bête déjà inscrite comme
// abattue (depuis une « Bête à terre » ou un ami), on complète la ligne (niveau, sexe, poids)
// et on retire le « Disparu » en double.
func (mo *Monitor) mergeGone() bool {
	changed := false
	for i := 0; i < len(mo.events); i++ {
		h := mo.events[i]
		if h.Type != "harvest" || h.Lvl != 0 || h.Sp == "" {
			continue
		}
		for j := range mo.events {
			g := mo.events[j]
			if g.Type != "gone" || g.Sp != h.Sp || g.Res != h.Res {
				continue
			}
			if g.T < h.T-2*3600*1000 || g.T > h.T+2*3600*1000 {
				continue
			}
			if h.Fur != "" && g.Fur != "" && !strings.EqualFold(h.Fur, g.Fur) {
				continue
			}
			if g.TR > 0 && (h.TR > g.TR*1.02 || h.TR < g.TR*0.85) {
				continue
			}
			mo.events[i].Lvl, mo.events[i].G, mo.events[i].W = g.Lvl, g.G, g.W
			mo.events = append(mo.events[:j], mo.events[j+1:]...)
			if j < i {
				i--
			}
			changed = true
			break
		}
	}
	return changed
}

// findDown : la « Bête à terre » (marque kid) d'avant ce prélèvement, la plus ancienne :
// d'abord une déjà fusionnée avec la même espèce, puis une encore sans espèce, puis n'importe laquelle.
func (mo *Monitor) findDown(kid string, kt int64, sp string) int {
	for pass := 0; pass < 3; pass++ {
		for i := range mo.events {
			e := mo.events[i]
			if e.Type != "down" || e.Kid != kid || e.T > kt+2*60*1000 || kt-e.T >= 3600*1000 {
				continue
			}
			if (pass == 0 && (sp == "" || e.Sp != sp)) || (pass == 1 && e.Sp != "") {
				continue
			}
			return i
		}
	}
	return -1
}

func fillFromKill(e *Event, k Kill, kid string) {
	if e.Sp != "" && e.Sp != k.Sp { // fusion avec la mauvaise disparition : on oublie niveau, sexe, poids
		e.Lvl, e.G, e.W = 0, "", 0
	}
	e.Type, e.Sp, e.TR, e.Fur, e.Kid = "harvest", k.Sp, k.Score, k.Fur, kid
	e.Medal, e.R = medalOfTier(k.Tier), furRarity(k.Sp, k.Fur)
}

// insertEvent ajoute une ligne au fil en gardant l'ordre chronologique.
func (mo *Monitor) insertEvent(ev Event) {
	i := sort.Search(len(mo.events), func(i int) bool { return mo.events[i].T > ev.T })
	mo.events = append(mo.events, Event{})
	copy(mo.events[i+1:], mo.events[i:])
	mo.events[i] = ev
}

var tiers = []string{"diamond", "gold", "silver", "bronze", "none"}

func (mo *Monitor) ingestLog(root map[string]interface{}) bool {
	added := false
	// Après la première lecture, un prélèvement qui apparaît vient d'être fait : on note quand.
	primed := mo.logPrimed
	mo.logPrimed = true
	for _, ev := range arr(root["HarvestHistory"]) {
		e := m(ev)
		sh := fmt.Sprintf("%d", uint32(num(e["SpeciesName"])))
		key := GD.HarvestSpecies[sh]
		if key == "" {
			continue
		}
		score := num(e["Score"])
		ts := int64(num(e["Timestamp"]))
		id := fmt.Sprintf("%d-%s-%.2f", ts, sh, score)
		if mo.knownKill[id] {
			continue
		}
		fur := GD.Variations[fmt.Sprintf("%d", uint32(num(e["VariationName"])))]
		tier := "none"
		if t := int(num(e["TrophyScore"])); t >= 0 && t < len(tiers) {
			tier = tiers[t]
		}
		if strings.Contains(strings.ToLower(fur), "great one") {
			tier = "greatone"
		}
		fresh := time.Now().Unix()-ts < 3*3600
		res, approx := mo.reserveFor(key, fresh)
		k := Kill{ID: id, T: ts, Sp: key, Fur: fur, Tier: tier, Score: math.Round(score*1000) / 1000, Res: res, Approx: approx, Src: "game"}
		if primed {
			k.Seen = time.Now().UnixMilli()
			diag("journal : prélèvement %s %.1f (%s), heure du jeu décalée de %d s par rapport au PC", key, k.Score, tier, time.Now().Unix()-ts)
		}
		mo.kills = append(mo.kills, k)
		mo.knownKill[id] = true
		added = true
	}
	if added {
		sort.Slice(mo.kills, func(i, j int) bool { return mo.kills[i].T > mo.kills[j].T })
		writeJSON(filepath.Join(mo.dataDir, "kills.json"), mo.kills)
		if mo.reconcile() {
			writeJSON(filepath.Join(mo.dataDir, "events.json"), mo.events)
		}
	}
	if !mo.linked {
		mo.linked = true
		mo.saveSettings()
	}
	return added
}

func (mo *Monitor) reserveFor(key string, fresh bool) (*int, bool) {
	cur := GD.Reserves[itoa(mo.current)]
	inCur := cur != nil && contains(cur.Species, key)
	if inCur && fresh {
		r := mo.current
		return &r, false
	}
	var all []int
	for _, i := range sortedReserveIdx() {
		if contains(GD.Reserves[itoa(i)].Species, key) {
			all = append(all, i)
		}
	}
	if len(all) == 1 {
		return &all[0], false
	}
	if inCur {
		r := mo.current
		return &r, true
	}
	if len(all) > 0 {
		return &all[0], true
	}
	return nil, true
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func (mo *Monitor) ingestZones(root map[string]interface{}) {
	mo.zones = map[string]int{}
	for _, rv := range arr(root["NZData"]) {
		r := m(rv)
		if int(num(r["ReserveId"])) != mo.current {
			continue
		}
		for _, zv := range arr(r["NeedZoneData"]) {
			z := m(zv)
			key := GD.HarvestSpecies[fmt.Sprintf("%d", uint32(num(z["AnimalTypeLocalizationName"])))]
			if key != "" {
				mo.zones[key]++
			}
		}
	}
}

// ---------- construction de la vue ----------

func (mo *Monitor) loadReserve(res int) map[string]interface{} {
	if p, ok := mo.pops[res]; ok {
		return p
	}
	b, err := readShared(filepath.Join(mo.saveDir, "animal_population_"+itoa(res)))
	if err != nil {
		return nil
	}
	d, err := ReadSave(b)
	if err != nil {
		return nil
	}
	if st, err := os.Stat(filepath.Join(mo.saveDir, "animal_population_"+itoa(res))); err == nil {
		mo.popTime[res] = st.ModTime().UnixMilli()
	}
	mo.pops[res] = first(d)
	return mo.pops[res]
}

func mergeSchedule(raw [][2]float64) []Slot {
	if len(raw) == 0 {
		return nil
	}
	var out []Slot
	for i, s := range raw {
		end := 24.0
		if i+1 < len(raw) {
			end = raw[i+1][0]
		}
		t := int(s[1])
		if len(out) > 0 && out[len(out)-1].T == t {
			out[len(out)-1].E = end
		} else {
			out = append(out, Slot{S: s[0], E: end, T: t})
		}
	}
	// fusion minuit
	if len(out) > 1 && out[0].T == out[len(out)-1].T && out[0].S == 0 && out[len(out)-1].E == 24 {
		last := out[len(out)-1]
		out[0].S = last.S
		out = out[:len(out)-1]
	}
	return out
}

func (mo *Monitor) View(res int) *View {
	if res < 0 {
		res = mo.current
	}
	if v, ok := mo.cache[res]; ok {
		return v
	}
	v := &View{Version: mo.version, SaveDir: mo.saveDir, Status: mo.status, Reserve: res, Current: mo.current,
		GameTime: mo.gameTime, Streak: mo.streak, Unharvested: mo.unharvested, Pending: mo.pending, Mp: mo.mpView()}
	if mo.sess != nil && mo.gameEnded == 0 {
		v.Playing, v.SessStart = true, mo.sess.Start
	}
	for _, i := range sortedReserveIdx() {
		r := GD.Reserves[itoa(i)]
		v.Reserves = append(v.Reserves, ReserveItem{i, r.Key, r.Name})
	}
	v.Names = map[string]string{}
	for k, s := range GD.Species {
		v.Names[k] = s.Name
	}
	r := GD.Reserves[itoa(res)]
	killsBy := map[string]int{}
	v.KillTiers = map[string]int{}
	y, mth, d := time.Now().Date()
	midnight := time.Date(y, mth, d, 0, 0, 0, 0, time.Local).Unix()
	v.Records = map[string]Record{}
	for _, k := range mo.kills {
		if validScore(k.Score) && k.Score > v.Records[k.Sp].Score {
			v.Records[k.Sp] = Record{k.Score, k.Tier, k.Fur, k.T}
		}
		killsBy[k.Sp]++
		v.KillTiers[k.Tier]++
		if k.T >= midnight {
			v.KillToday++
		}
	}
	v.KillCount = len(mo.kills)
	if len(mo.kills) > 400 {
		v.Kills = mo.kills[:400]
	} else {
		v.Kills = mo.kills
	}
	n := len(mo.events)
	for i := n - 1; i >= 0 && len(v.Events) < 400; i-- {
		if mo.events[i].Res == res {
			v.Events = append(v.Events, mo.events[i])
		}
	}
	if r == nil {
		v.Unknown = res >= 0 && mo.saveDir != ""
		mo.cache[res] = v
		return v
	}
	v.ReserveKey, v.ReserveName = r.Key, r.Name
	v.File = "animal_population_" + itoa(res)
	root := mo.loadReserve(res)
	v.FileTime = mo.popTime[res]
	views := map[string]*SpeciesView{}
	for _, key := range r.Species {
		s := GD.Species[key]
		if s == nil {
			continue
		}
		sv := &SpeciesView{Key: key, Name: s.Name, Cls: s.Cls, Levels: s.Levels, HasGO: s.Greatone, Furs: map[string][]FurStat{}, Kills: killsBy[key]}
		sv.Schedule = mergeSchedule(GD.Schedules[itoa(res)][key])
		if res == mo.current {
			sv.Zones = mo.zones[key]
		}
		views[key] = sv
	}
	furCount := map[string]int{}
	if root != nil {
		v.HasPop = true
		nodes := GD.PopNodes[itoa(res)]
		for _, pv := range arr(root["Populations"]) {
			P := m(pv)
			key := nodes[fmt.Sprintf("%d", uint32(num(P["NameHashId"])))]
			s, sv := GD.Species[key], views[key]
			if s == nil || sv == nil {
				continue
			}
			for _, gv := range arr(P["Groups"]) {
				g := Group{}
				for _, av := range arr(m(gv)["Animals"]) {
					a := m(av)
					e := describe(res, key, s, a)
					an := Animal{G: e.G, Lvl: e.Lvl, W: round2(e.W), TR: round2(e.TR), Medal: e.Medal, Fur: e.Fur, R: e.R, GO: e.Medal == "go"}
					g.Animals = append(g.Animals, an)
					if an.TR > g.Best {
						g.Best = an.TR
					}
					if an.G == "m" {
						sv.M++
					} else {
						sv.F++
					}
					switch an.Medal {
					case "go":
						sv.GO++
					case "diamond":
						sv.Dia++
					case "gold":
						sv.Gold++
					}
					if !an.GO {
						if an.R == 3 {
							sv.VRare++
						} else if an.R == 2 {
							sv.Rare++
						}
					}
					gk := map[string]string{"m": "male", "f": "female"}[an.G]
					if an.GO {
						gk = "great_one_" + gk
					}
					furCount[key+"|"+gk+"|"+an.Fur]++
				}
				sort.Slice(g.Animals, func(i, j int) bool { return g.Animals[i].TR > g.Animals[j].TR })
				if len(g.Animals) > 0 {
					sv.Groups = append(sv.Groups, g)
				}
			}
		}
	}
	for _, key := range r.Species {
		sv := views[key]
		if sv == nil {
			continue
		}
		s := GD.Species[key]
		for gk, furs := range s.Furs {
			tot := s.Tot[gk]
			for _, f := range furs {
				sv.Furs[gk] = append(sv.Furs[gk], FurStat{Label: f.Label, P: f.W / tot * 100, R: f.R, N: furCount[key+"|"+gk+"|"+f.Label]})
			}
			sort.Slice(sv.Furs[gk], func(i, j int) bool { return sv.Furs[gk][i].P > sv.Furs[gk][j].P })
		}
		sort.Slice(sv.Groups, func(i, j int) bool {
			if len(sv.Groups[i].Animals) != len(sv.Groups[j].Animals) {
				return len(sv.Groups[i].Animals) > len(sv.Groups[j].Animals)
			}
			return sv.Groups[i].Best > sv.Groups[j].Best
		})
		v.Total += sv.M + sv.F
		v.Dia += sv.Dia
		v.GO += sv.GO
		v.Rare += sv.Rare
		v.VRare += sv.VRare
		v.Species = append(v.Species, sv)
	}
	sort.Slice(v.Species, func(i, j int) bool {
		return v.Species[i].Cls < v.Species[j].Cls || (v.Species[i].Cls == v.Species[j].Cls && v.Species[i].Name < v.Species[j].Name)
	})
	mo.cache[res] = v
	return v
}

func round2(x float64) float64 { return math.Round(x*100) / 100 }

// validScore écarte les scores inconnus (0) ou de remplissage (9999 dans certains imports).
func validScore(x float64) bool { return x > 0 && x < 9999 }
