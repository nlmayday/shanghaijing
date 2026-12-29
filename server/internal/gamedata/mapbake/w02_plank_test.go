package mapbake

import (
	"math"
	"path/filepath"
	"testing"
)

// 2026-12-29 黑水泽铺板路（图集第 6 行）：图集只有 plank 与 shallow_water、bank、dry、mud 的过渡格，
// 没有 plank>bog、plank>deep，所以木板的四邻只能是这五种地表之一。

const plankStepM = 0.5

var plankNeighbours = map[string]bool{"plank": true, "shallow_water": true, "bank": true, "dry": true, "mud": true}

func TestW02PlankNeighboursHaveTransitionCells(t *testing.T) {
	m := mustParse(t, string(readFile(t, filepath.Join(mapsRoot, "w02", "map.yaml"))))
	var planks []GroundPath
	for _, p := range m.Ground.Paths {
		if p.Material == "plank" {
			planks = append(planks, p)
		}
	}
	for _, a := range m.Ground.Areas {
		if a.Material == "plank" {
			t.Fatal("plank is a road material; w02 paints it as paths only")
		}
	}
	if len(planks) == 0 {
		t.Fatal("w02 has no plank road")
	}
	total := 0.0
	seen := map[[2]int]bool{}
	for _, pa := range planks {
		poly := metrePoly(pa.Points)
		for i := 0; i+1 < len(poly); i++ {
			total += math.Hypot(poly[i+1][0]-poly[i][0], poly[i+1][1]-poly[i][1])
		}
		half := metres(pa.Width) / 2
		lo, hi := poly[0], poly[0]
		for _, q := range poly {
			lo = [2]float64{math.Min(lo[0], q[0]), math.Min(lo[1], q[1])}
			hi = [2]float64{math.Max(hi[0], q[0]), math.Max(hi[1], q[1])}
		}
		for x := math.Floor((lo[0]-half)/plankStepM) * plankStepM; x <= hi[0]+half; x += plankStepM {
			for y := math.Floor((lo[1]-half)/plankStepM) * plankStepM; y <= hi[1]+half; y += plankStepM {
				k := [2]int{int(math.Round(x / plankStepM)), int(math.Round(y / plankStepM))}
				if seen[k] || groundAt(m.Ground, [2]float64{x, y}) != "plank" {
					continue
				}
				seen[k] = true
				for _, d := range [][2]float64{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
					q := [2]float64{x + d[0]*plankStepM, y + d[1]*plankStepM}
					if got := groundAt(m.Ground, q); !plankNeighbours[got] {
						t.Errorf("plank at (%.1f, %.1f) borders %s at (%.1f, %.1f): no transition cell", x, y, got, q[0], q[1])
					}
				}
			}
		}
	}
	t.Logf("plank road %.1f m in %d paths", total, len(planks))
}
