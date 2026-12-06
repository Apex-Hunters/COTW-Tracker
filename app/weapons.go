package main

import (
	"fmt"
	"path/filepath"
	"sort"
	"time"
)

// Compteurs d'une arme tels que le jeu les enregistre (thp_player_profile_adf → WeaponData).
type WStat struct {
	F   int     `json:"f"`   // tirs
	M   int     `json:"m"`   // ratés
	K   int     `json:"k"`   // animaux tués
	O   int     `json:"o"`   // tués en une balle
	Far float64 `json:"far"` // plus long tir dans un organe vital (m)
}

// Évènement : variation des compteurs d'une arme entre deux lectures.
type WEvent struct {
	T   int64   `json:"t"` // ms
	W   string  `json:"w"`
	F   int     `json:"f"`
	M   int     `json:"m"`
	K   int     `json:"k"`
	O   int     `json:"o"`
	Far float64 `json:"far,omitempty"` // nouveau record de tir vital (m)
}

type weaponStore struct {
	Snap   map[string]WStat `json:"snap"`
	Events []WEvent         `json:"events"`
	Since  int64            `json:"since"`
}

func (mo *Monitor) weaponsPath() string { return filepath.Join(mo.dataDir, "weapons.json") }

func (mo *Monitor) ingestProfile(root map[string]interface{}, mod int64) {
	cur := map[string]WStat{}
	for _, wv := range arr(root["WeaponData"]) {
		w := m(wv)
		h := uint32(num(w["EquipmentHash"]))
		if h == 0 {
			continue
		}
		cur[fmt.Sprintf("%d", h)] = WStat{F: int(num(w["ShotsFired"])), M: int(num(w["ShotsMissed"])), K: int(num(w["TotalKills"])),
			O: int(num(w["TotalOneShotKills"])), Far: num(w["FurthestVitalOrganShotDistance"])}
	}
	if len(cur) == 0 {
		return
	}
	if mo.wstore.Snap != nil {
		t := mod
		if t <= 0 {
			t = time.Now().UnixMilli()
		}
		for k, c := range cur {
			p := mo.wstore.Snap[k]
			e := WEvent{T: t, W: k, F: c.F - p.F, M: c.M - p.M, K: c.K - p.K, O: c.O - p.O}
			if c.Far > p.Far+0.01 {
				e.Far = c.Far // record personnel battu pendant ce tir
			}
			if e.F > 0 || e.K > 0 {
				if e.F < 0 {
					e.F = 0
				}
				if e.M < 0 {
					e.M = 0
				}
				if e.K < 0 {
					e.K = 0
				}
				if e.O < 0 {
					e.O = 0
				}
				mo.wstore.Events = append(mo.wstore.Events, e)
			}
		}
		if len(mo.wstore.Events) > 20000 {
			mo.wstore.Events = mo.wstore.Events[len(mo.wstore.Events)-20000:]
		}
	}
	if mo.wstore.Since == 0 {
		mo.wstore.Since = time.Now().UnixMilli()
	}
	mo.wstore.Snap = cur
	writeJSON(mo.weaponsPath(), mo.wstore)
}

type WeaponTotal struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	WStat
}

type StatsView struct {
	Kills   []StatKill        `json:"kills"`
	WEvents []WEvent          `json:"wevents"`
	Weapons []WeaponTotal     `json:"weapons"`
	WNames  map[string]string `json:"wnames"`
	Names   map[string]string `json:"names"`
	Since   int64             `json:"since"` // début du suivi des armes (ms)
	Oldest  int64             `json:"oldest"`
}

type StatKill struct {
	T     int64   `json:"t"`
	Sp    string  `json:"sp"`
	Tier  string  `json:"tier"`
	Score float64 `json:"score"`
	Fur   string  `json:"fur"`
	Res   *int    `json:"res"`
}

func weaponName(id string) string {
	if n, ok := GD.Weapons[id]; ok {
		return n
	}
	return "Arme #" + id
}

func (mo *Monitor) Stats() *StatsView {
	v := &StatsView{WNames: map[string]string{}, Names: map[string]string{}}
	for _, k := range mo.kills {
		v.Kills = append(v.Kills, StatKill{k.T, k.Sp, k.Tier, k.Score, k.Fur, k.Res})
		if v.Oldest == 0 || k.T*1000 < v.Oldest {
			v.Oldest = k.T * 1000
		}
	}
	v.WEvents = mo.wstore.Events
	v.Since = mo.wstore.Since
	for id, s := range mo.wstore.Snap {
		if s.F == 0 && s.K == 0 {
			continue
		}
		v.Weapons = append(v.Weapons, WeaponTotal{id, weaponName(id), s})
	}
	sort.Slice(v.Weapons, func(i, j int) bool { return v.Weapons[i].K > v.Weapons[j].K })
	for _, e := range v.WEvents {
		v.WNames[e.W] = weaponName(e.W)
	}
	for _, w := range v.Weapons {
		v.WNames[w.ID] = w.Name
	}
	for k, s := range GD.Species {
		v.Names[k] = s.Name
	}
	return v
}
