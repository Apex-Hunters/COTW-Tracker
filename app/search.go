package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ---------- recherche multi-réserves ----------

type Found struct {
	Res   int     `json:"res"`
	Sp    string  `json:"sp"`
	G     string  `json:"g"`
	Lvl   int     `json:"lvl"`
	W     float64 `json:"w"`
	TR    float64 `json:"tr"`
	Medal string  `json:"medal"`
	Fur   string  `json:"fur"`
	R     int     `json:"r"`
	Grp   int     `json:"grp"` // taille du groupe (1 = solitaire)
}

type SearchResult struct {
	Total   int     `json:"total"` // nombre d'animaux correspondants (avant la limite)
	Items   []Found `json:"items"`
	Scanned []int   `json:"scanned"` // réserves dont la population a été lue
}

// reloadReserve relit la population d'une réserve si le fichier a changé depuis la dernière lecture.
func (mo *Monitor) reloadReserve(res int) map[string]interface{} {
	p := filepath.Join(mo.saveDir, "animal_population_"+itoa(res))
	st, err := os.Stat(p)
	if err != nil {
		return nil
	}
	if res != mo.current && st.ModTime().UnixMilli() > mo.popTime[res] {
		delete(mo.pops, res)
	}
	return mo.loadReserve(res)
}

// Search : want = critères (go, diamond, gold, vrare, rare), au moins un doit être vrai (aucun = tout).
func (mo *Monitor) Search(sp, g, fur string, want map[string]bool, limit int) *SearchResult {
	out := &SearchResult{Items: []Found{}, Scanned: []int{}}
	for _, res := range sortedReserveIdx() {
		r := GD.Reserves[itoa(res)]
		if r == nil || (sp != "" && !contains(r.Species, sp)) {
			continue
		}
		root := mo.reloadReserve(res)
		if root == nil {
			continue
		}
		out.Scanned = append(out.Scanned, res)
		nodes := GD.PopNodes[itoa(res)]
		for _, pv := range arr(root["Populations"]) {
			P := m(pv)
			key := nodes[fmt.Sprintf("%d", uint32(num(P["NameHashId"])))]
			s := GD.Species[key]
			if s == nil || (sp != "" && key != sp) {
				continue
			}
			for _, gv := range arr(P["Groups"]) {
				animals := arr(m(gv)["Animals"])
				for _, av := range animals {
					e := describe(res, key, s, m(av))
					if g != "" && e.G != g {
						continue
					}
					if fur != "" && !strings.EqualFold(e.Fur, fur) {
						continue
					}
					if len(want) > 0 {
						ok := (want["go"] && e.Medal == "go") || (want["diamond"] && e.Medal == "diamond") ||
							(want["gold"] && e.Medal == "gold") || (want["vrare"] && e.R == 3 && e.Medal != "go") ||
							(want["rare"] && e.R == 2 && e.Medal != "go")
						if !ok {
							continue
						}
					}
					out.Total++
					out.Items = append(out.Items, Found{res, key, e.G, e.Lvl, round2(e.W), round2(e.TR), e.Medal, e.Fur, e.R, len(animals)})
				}
			}
		}
	}
	rank := map[string]int{"go": 0, "diamond": 1, "gold": 2, "silver": 3, "bronze": 4}
	sort.Slice(out.Items, func(i, j int) bool {
		a, b := out.Items[i], out.Items[j]
		ra, oka := rank[a.Medal]
		rb, okb := rank[b.Medal]
		if !oka {
			ra = 9
		}
		if !okb {
			rb = 9
		}
		if ra != rb {
			return ra < rb
		}
		if a.R != b.R {
			return a.R > b.R
		}
		return a.TR > b.TR
	})
	if len(out.Items) > limit {
		out.Items = out.Items[:limit]
	}
	return out
}

// Liste des espèces (présentes dans au moins une réserve) avec leurs fourrures, pour les filtres.
type SpeciesInfo struct {
	Name string    `json:"name"`
	Cls  int       `json:"cls"`
	Furs []FurInfo `json:"furs"`
}

type FurInfo struct {
	Label string `json:"label"`
	R     int    `json:"r"`
}

func speciesCatalog() map[string]SpeciesInfo {
	out := map[string]SpeciesInfo{}
	for _, r := range GD.Reserves {
		for _, k := range r.Species {
			s := GD.Species[k]
			if s == nil {
				continue
			}
			if _, ok := out[k]; ok {
				continue
			}
			seen := map[string]bool{}
			info := SpeciesInfo{Name: s.Name, Cls: s.Cls}
			for _, fl := range s.Furs {
				for _, f := range fl {
					if !seen[f.Label] {
						seen[f.Label] = true
						info.Furs = append(info.Furs, FurInfo{f.Label, f.R})
					}
				}
			}
			sort.Slice(info.Furs, func(i, j int) bool {
				if info.Furs[i].R != info.Furs[j].R {
					return info.Furs[i].R < info.Furs[j].R
				}
				return info.Furs[i].Label < info.Furs[j].Label
			})
			out[k] = info
		}
	}
	return out
}
