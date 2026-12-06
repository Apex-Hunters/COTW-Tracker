package main

import (
	_ "embed"
	"encoding/json"
	"math"
	"sort"
	"strconv"
)

//go:embed data.json
var dataJSON []byte

type Fur struct {
	Key, Label string
	W          float64
	R          int
}

func (f *Fur) UnmarshalJSON(b []byte) error {
	var a []interface{}
	if err := json.Unmarshal(b, &a); err != nil {
		return err
	}
	f.Key, _ = a[0].(string)
	f.Label, _ = a[1].(string)
	f.W, _ = a[2].(float64)
	r, _ := a[3].(float64)
	f.R = int(r)
	return nil
}

type Species struct {
	Name     string             `json:"name"`
	Cls      int                `json:"cls"`
	Levels   int                `json:"levels"`
	Furs     map[string][]Fur   `json:"furs"`
	Tot      map[string]float64 `json:"tot"`
	Diamond  float64            `json:"diamond"`
	Dgender  string             `json:"dgender"`
	Trophy   map[string]float64 `json:"trophy"`
	Greatone bool               `json:"greatone"`
	Lv       []float64          `json:"lv"`
}

type Reserve struct {
	Key     string   `json:"key"`
	Name    string   `json:"name"`
	Species []string `json:"species"`
}

type GameData struct {
	Species        map[string]*Species                `json:"species"`
	Reserves       map[string]*Reserve                `json:"reserves"`
	HarvestSpecies map[string]string                  `json:"harvestSpecies"`
	Variations     map[string]string                  `json:"variations"`
	PopNodes       map[string]map[string]string       `json:"popNodes"`
	Schedules      map[string]map[string][][2]float64 `json:"schedules"`
	Weapons        map[string]string                  `json:"weapons"`
	I18nRaw        json.RawMessage                    `json:"i18n"`
}

var GD GameData

func loadData() {
	if err := json.Unmarshal(dataJSON, &GD); err != nil {
		panic(err)
	}
	if len(GD.I18nRaw) == 0 {
		GD.I18nRaw = json.RawMessage("{}")
	}
}

func itoa(i int) string { return strconv.Itoa(i) }

// --- fourrure à partir de la graine (algorithme du jeu, 32 bits) ---
func seedProbability(seed uint32) float64 {
	x := seed*0x343FD + 0x269EC3
	c := ((x >> 16) | 0x3F8000) << 8
	return float64(math.Float32frombits(c)) - 1
}

func furForSeed(sp *Species, gkey string, seed uint32) *Fur {
	furs := sp.Furs[gkey]
	if len(furs) == 0 {
		return nil
	}
	tot := sp.Tot[gkey]
	p := seedProbability(seed)
	cum := 0.0
	for i := range furs {
		cum += furs[i].W / tot
		if cum >= p {
			return &furs[i]
		}
	}
	return &furs[len(furs)-1]
}

func levelFor(sp *Species, w float64, great bool) int {
	if great {
		return 10
	}
	lvl := 1
	for i, lo := range sp.Lv {
		if w >= lo {
			lvl = i + 1
		}
	}
	return lvl
}

func medalFor(sp *Species, tr float64, great bool) string {
	if great {
		return "go"
	}
	for _, t := range []string{"diamond", "gold", "silver", "bronze"} {
		if v, ok := sp.Trophy[t]; ok && tr >= v {
			return t
		}
	}
	return ""
}

func sortedReserveIdx() []int {
	var out []int
	for k := range GD.Reserves {
		i, _ := strconv.Atoi(k)
		out = append(out, i)
	}
	sort.Ints(out)
	return out
}
