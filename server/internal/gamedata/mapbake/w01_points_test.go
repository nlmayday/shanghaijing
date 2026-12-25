package mapbake

import (
	"math"
	"path/filepath"
	"strings"
	"testing"

	rgeom "github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// ISS-305④ density plan 1 (controller ruling 2026-12-14, user approved the
// w01 hash change 2026-12-15): every normal band of w01 spawns on 18 fixed
// points (03_content/10§5.1 "点位数 18，随机取合法空点") laid out on a
// hexagonal lattice 10 m apart, each point a 1 m circle holding one living
// monster at a time. ISS-304: every point a w01 pool spawns on, the dev
// training spot included, keeps 18 m from the safe zone edge
// (03_content/10§7 item 7), lies on walkable ground and keeps off the main
// loop routes.

const (
	bandPoints     = 18
	bandSpacingMM  = 10_000
	bandPointRMM   = 1000
	latticeSlackMM = 1 // decimal metres with three places round the √3 rows
)

// w01Pool is a w01 spawn_groups row and the map circles it names.
type w01Pool struct {
	id         string
	devOnly    bool
	alive      int64
	onePerPt   bool
	circles    []SpawnCircle
	minSpacing any
}

func w01Pools(t *testing.T, m *Map) []w01Pool {
	t.Helper()
	byID := map[string]SpawnCircle{}
	for _, c := range m.SpawnCircles {
		byID[c.ID] = c
	}
	var out []w01Pool
	for _, r := range repoSnapshot(t).Rows("world/spawn_groups") {
		if r["map_id"] != "w01" {
			continue
		}
		p := w01Pool{id: r["id"].(string), minSpacing: r["min_spacing_m"]}
		p.alive, _ = r["alive_limit"].(int64)
		p.onePerPt, _ = r["one_per_point"].(bool)
		tags, _ := r["tags"].([]any)
		for _, tg := range tags {
			p.devOnly = p.devOnly || tg == "dev_only"
		}
		pts, _ := r["points"].([]any)
		for _, id := range pts {
			c, ok := byID[id.(string)]
			if !ok {
				t.Fatalf("pool %s: point %v not on w01", p.id, id)
			}
			p.circles = append(p.circles, c)
		}
		out = append(out, p)
	}
	if len(out) == 0 {
		t.Fatal("no w01 spawn pools")
	}
	return out
}

func w01Map(t *testing.T) *Map {
	t.Helper()
	return mustParse(t, string(readFile(t, filepath.Join(w01Dir, "map.yaml"))))
}

func TestW01NormalBandsOnHexPoints(t *testing.T) {
	bands := 0
	for _, p := range w01Pools(t, w01Map(t)) {
		// Dev-only spots and the elite pool (EL-QH-1, three fixed points;
		// controller 2026-12-16) are not normal bands.
		if p.devOnly || !strings.HasSuffix(p.id, "_normal") {
			continue
		}
		bands++
		if len(p.circles) != bandPoints {
			t.Errorf("%s: %d points, want %d", p.id, len(p.circles), bandPoints)
			continue
		}
		if !p.onePerPt || p.alive <= 0 || p.alive > bandPoints {
			t.Errorf("%s: one_per_point %v alive_limit %d, want one monster per point and at most %d alive", p.id, p.onePerPt, p.alive, bandPoints)
		}
		if p.minSpacing != nil {
			t.Errorf("%s: min_spacing_m %v still set; the fixed points space the band (plan 1 replaces plan 2)", p.id, p.minSpacing)
		}
		for _, c := range p.circles {
			if c.Circle.R != bandPointRMM || !c.Enabled || c.DevOnly {
				t.Errorf("%s: point %s radius %d mm enabled %v, want an enabled %d mm formal point", p.id, c.ID, c.Circle.R, c.Enabled, bandPointRMM)
			}
		}
		checkHexLattice(t, p.id, p.circles)
	}
	if bands != 3 {
		t.Fatalf("%d normal bands on w01, want 3", bands)
	}
}

// checkHexLattice: no two points closer than the spacing, every point has a
// neighbour at the spacing, and the neighbours join all points into one
// patch (a hexagonal lattice cut, not scattered rows).
func checkHexLattice(t *testing.T, id string, cs []SpawnCircle) {
	t.Helper()
	near := func(d2 int64) bool {
		d := math.Sqrt(float64(d2))
		return math.Abs(d-bandSpacingMM) <= latticeSlackMM
	}
	adj := make([][]int, len(cs))
	for i := range cs {
		for j := range cs {
			if i == j {
				continue
			}
			d2 := rgeom.Dist2(cs[i].Circle.C, cs[j].Circle.C)
			if lo := int64(bandSpacingMM - latticeSlackMM); d2 < lo*lo {
				t.Errorf("%s: points %s and %s are %.0f mm apart, under %d", id, cs[i].ID, cs[j].ID, math.Sqrt(float64(d2)), bandSpacingMM)
			}
			if near(d2) {
				adj[i] = append(adj[i], j)
			}
		}
		if len(adj[i]) == 0 {
			t.Errorf("%s: point %s has no neighbour %d mm away", id, cs[i].ID, bandSpacingMM)
		}
	}
	seen, stack := map[int]bool{0: true}, []int{0}
	for len(stack) > 0 {
		i := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, j := range adj[i] {
			if !seen[j] {
				seen[j] = true
				stack = append(stack, j)
			}
		}
	}
	if len(seen) != len(cs) {
		t.Errorf("%s: only %d of %d points join into one lattice patch", id, len(seen), len(cs))
	}
}

// Every circle a w01 pool spawns on (normal points and dev circles alike,
// ISS-304: no dev exemption) keeps the formal gap from every safe zone,
// lies wholly on walkable ground and does not touch a main loop route.
// The one tutorial circle (ISS-330, controller 2026-12-25) keeps the
// tutorial gap instead (TestW01TutorialFoxPoint checks the rest of it).
func TestW01PoolPointsClearOfCampLoopAndBlockers(t *testing.T) {
	m := w01Map(t)
	rules := formalRules(t)
	g := newGeom(m)
	for _, p := range w01Pools(t, m) {
		for _, c := range p.circles {
			ci := c.Circle
			gap := rules.SpawnSafeGapMM
			if c.Tutorial {
				gap = rules.TutorialSpawnSafeGapMM
			}
			for _, z := range m.SafeZones {
				if !circleClearOfZone(ci, z.Shape, gap) {
					t.Errorf("%s/%s: edge closer than %d mm to safe zone %s", p.id, c.ID, gap, z.ID)
				}
			}
			for k := range 16 {
				a := 2 * math.Pi * float64(k) / 16
				q := Pt{X: ci.C.X + int64(math.Round(float64(ci.R)*math.Cos(a))), Y: ci.C.Y + int64(math.Round(float64(ci.R)*math.Sin(a)))}
				if !g.standable(ci.C) || !g.standable(q) {
					t.Errorf("%s/%s: circle is not wholly walkable (at %v)", p.id, c.ID, q)
					break
				}
			}
			for _, r := range m.Routes {
				if r.Enabled && r.Type == MainLoopRoute && !pointClearOfRoute(ci.C, r.Points, ci.R+1) {
					t.Errorf("%s/%s: circle touches main loop route %s", p.id, c.ID, r.ID)
				}
			}
		}
	}
}

func circleClearOfZone(c Circle, z Shape, gap int64) bool {
	need := c.R + gap
	if z.Circle != nil {
		sum := need + z.Circle.R
		return rgeom.Dist2(c.C, z.Circle.C) >= sum*sum
	}
	return rgeom.PolyDistAtLeast(z.Polygon, c.C, need)
}

func pointClearOfRoute(p Pt, route []Pt, r int64) bool {
	for i := 0; i+1 < len(route); i++ {
		if !rgeom.SegDistAtLeast(p, route[i], route[i+1], r) {
			return false
		}
	}
	return true
}
