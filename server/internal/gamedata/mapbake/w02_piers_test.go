package mapbake

import (
	"math"
	"path/filepath"
	"strings"
	"testing"
)

// 2026-12-29 E 线他方请求 6 交付：黑水泽三条路线（干岸环 loop_bs_dry、泽心环 loop_bs_heart、
// 沉船捷径 path_bs_wreck）穿浅水的路段换成架空栈道（摆件 ID 以 bs_pierway_ 开头），栈道下面的
// 临时 bank 路带去掉、露出浅水。栈道件的米制接头（相对锚点，x 东 y 北）取 BATCH.md：
// 直段 (±2,0)（镜像后南北），斜直段 (±√2,∓√2)，90° 转角 (2,0)/(0,2)，45° 转角 (2,0)/(−√2,√2)；
// 镜像把东北两轴互换。栈道不进占地表，不挡路（w02_layout_test 的 bs_pier 前缀检查）。

const (
	pierwayPrefix   = "bs_pierway_"
	pierRouteTolM   = 1.3 // 栈道中线离路线中线
	pierJoinTolM    = 0.01
	pierHalfWidthM  = 1.1
	pierDeckMarginM = 0.2
)

var (
	rt2        = math.Sqrt2
	pierJoints = map[string][][2]float64{
		"ENV_W02CAMP_PIERSTRAIGHT_LANDMARK_V001": {{-2, 0}, {2, 0}},
		"ENV_W02CAMP_PIERDIAG_LANDMARK_V001":     {{rt2, -rt2}, {-rt2, rt2}},
		"ENV_W02CAMP_PIERTURN90_LANDMARK_V001":   {{2, 0}, {0, 2}},
		"ENV_W02CAMP_PIERTURN45_LANDMARK_V001":   {{2, 0}, {-rt2, rt2}},
	}
	pierRoutes = []string{"loop_bs_dry", "loop_bs_heart", "path_bs_wreck"}
)

type pierPiece struct {
	id, art string
	at      [2]float64
	joints  [][2]float64 // absolute
}

func (p pierPiece) turn() bool { return strings.Contains(p.art, "TURN") }

func w02Pierways(t *testing.T, m *Map) []pierPiece {
	t.Helper()
	var out []pierPiece
	for _, p := range m.Props {
		if !strings.HasPrefix(p.ID, pierwayPrefix) {
			continue
		}
		rel, ok := pierJoints[p.ArtID]
		if !ok {
			t.Errorf("%s: %s is not a pier piece", p.ID, p.ArtID)
			continue
		}
		pc := pierPiece{id: p.ID, art: p.ArtID, at: mpt(p.At)}
		for _, j := range rel {
			if p.Mirror {
				j = [2]float64{j[1], j[0]}
			}
			pc.joints = append(pc.joints, [2]float64{pc.at[0] + j[0], pc.at[1] + j[1]})
		}
		out = append(out, pc)
	}
	return out
}

func routePolys(m *Map, ids []string) [][][2]float64 {
	var out [][][2]float64
	for _, r := range m.Routes {
		for _, id := range ids {
			if r.ID == id {
				out = append(out, metrePoly(r.Points))
			}
		}
	}
	return out
}

func polylineDist(poly [][2]float64, p [2]float64) float64 {
	d := math.Inf(1)
	for i := 0; i+1 < len(poly); i++ {
		d = math.Min(d, segPointDist(poly[i], poly[i+1], p))
	}
	return d
}

// groundAt is the client's ground material at p: default, then areas, then
// paths, later ones on top (data/maps/README.md §3.1).
func groundAt(g *Ground, p [2]float64) string {
	mat := g.Default
	for _, a := range g.Areas {
		if inPolygon(metrePoly(a.Polygon), p) {
			mat = a.Material
		}
	}
	for _, pa := range g.Paths {
		if polylineDist(metrePoly(pa.Points), p) <= metres(pa.Width)/2 {
			mat = pa.Material
		}
	}
	return mat
}

func TestW02PierwaysFollowTheRoutesOverWater(t *testing.T) {
	m := mustParse(t, string(readFile(t, filepath.Join(mapsRoot, "w02", "map.yaml"))))
	pieces := w02Pierways(t, m)
	used := map[string]bool{}
	for _, p := range pieces {
		used[p.art] = true
	}
	for _, art := range []string{"ENV_W02CAMP_PIERDIAG_LANDMARK_V001", "ENV_W02CAMP_PIERTURN45_LANDMARK_V001", "ENV_W02CAMP_PIERSTRAIGHT_LANDMARK_V001"} {
		if !used[art] {
			t.Errorf("no walkway piece uses %s", art)
		}
	}
	routes := routePolys(m, pierRoutes)
	if len(routes) != len(pierRoutes) {
		t.Fatalf("w02 has %d of the %d walkway routes", len(routes), len(pierRoutes))
	}
	for _, p := range pieces {
		for _, j := range p.joints {
			for k := 0; k <= 8; k++ {
				f := float64(k) / 8
				q := [2]float64{p.at[0] + f*(j[0]-p.at[0]), p.at[1] + f*(j[1]-p.at[1])}
				near := math.Inf(1)
				for _, r := range routes {
					near = math.Min(near, polylineDist(r, q))
				}
				if near > pierRouteTolM {
					t.Errorf("%s: centre line at (%.2f,%.2f) is %.2f m off the route, want ≤ %.1f", p.id, q[0], q[1], near, pierRouteTolM)
					break
				}
			}
		}
		if mat := groundAt(m.Ground, p.at); mat != "shallow_water" {
			t.Errorf("%s stands on %s, want shallow_water (the bank strip under a walkway is removed)", p.id, mat)
		}
	}
	pierTurnsJoinRuns(t, pieces)
	pierDecksClear(t, m, pieces)
}

// pierTurnsJoinRuns: every turn piece meets the end of a straight run.
func pierTurnsJoinRuns(t *testing.T, pieces []pierPiece) {
	t.Helper()
	for _, p := range pieces {
		if !p.turn() {
			continue
		}
		joined := false
		for _, j := range p.joints {
			for _, q := range pieces {
				if q.turn() {
					continue
				}
				for _, e := range q.joints {
					if math.Hypot(e[0]-j[0], e[1]-j[1]) < pierJoinTolM {
						joined = true
					}
				}
			}
		}
		if !joined {
			t.Errorf("%s: no straight run ends at its joints", p.id)
		}
	}
}

// pierDecksClear: no other prop stands on a walkway deck.
func pierDecksClear(t *testing.T, m *Map, pieces []pierPiece) {
	t.Helper()
	for _, o := range m.Props {
		if strings.HasPrefix(o.ID, pierwayPrefix) {
			continue
		}
		at := mpt(o.At)
		for _, p := range pieces {
			for _, j := range p.joints {
				if segPointDist(p.at, j, at) < pierHalfWidthM+pierDeckMarginM {
					t.Errorf("prop %s stands on walkway %s", o.ID, p.id)
				}
			}
		}
	}
}
