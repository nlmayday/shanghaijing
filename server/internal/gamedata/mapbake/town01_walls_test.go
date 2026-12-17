package mapbake

import (
	"math"
	"strings"
	"testing"

	rgeom "github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// P2-D17 town01 walls: the wall blockers keep 2 m from exit, landmark and
// NPC circles and from the landing points, except the reviewed pairs where
// the wall meets its own gate (or the closed Kunlun gate); the three open
// gates leave a gap inside the gate circle; Kunlun is sealed; inside the
// walls no slit narrower than 2.5 m is left (a player body can get stuck).

// town01WallExempt are the (wall blocker, circle) pairs closer than 2 m by
// design: the controller's plan prints them under EXEMPT.
var town01WallExempt = map[[2]string]bool{
	{"blk_sh_wall_s_cy_e", "gate_sh_cy"}: true, {"blk_sh_wall_s_qh_w", "gate_sh_qh"}: true,
	{"blk_sh_wall_s_qh_e", "gate_sh_qh"}: true, {"blk_sh_wall_e_s", "gate_sh_qh"}: true,
	{"blk_sh_wall_e_s", "gate_sh_bs"}: true, {"blk_sh_wall_e_n", "gate_sh_bs"}: true,
	{"blk_sh_wall_n_kunlun", "lm_sh_kunlun_gate"}: true, {"blk_sh_wall_w", "gate_sh_cy"}: true,
	{"blk_sh_wall_s_cy_w", "gate_sh_cy"}: true,
}

// town01WallOutline is the inside of the city wall (centre line).
var town01WallOutline = [][2]float64{{4, 18}, {36, 18}, {36, 4}, {124, 4}, {124, 18}, {156, 18}, {156, 156.5}, {4, 156.5}}

const (
	wallKeepM   = 2.0
	slitGridM   = 0.25
	slitBodyM   = 2.5 // a disk this wide must fit everywhere inside the walls
	slitMaxArea = 1.5 // m²: a connected uncovered patch this large fails
)

func town01WallBlockers(m *Map) []Blocker {
	var out []Blocker
	for _, b := range m.Blockers {
		if strings.HasPrefix(b.ID, "blk_sh_wall_") {
			out = append(out, b)
		}
	}
	return out
}

func TestTown01WallsKeepFromCircles(t *testing.T) {
	m := town01Map(t)
	type ring struct {
		id string
		c  Circle
	}
	var rings []ring
	for _, mk := range m.Markers {
		if mk.Type == "GATE" || mk.Type == "LANDMARK" || mk.Type == "NPC" {
			rings = append(rings, ring{mk.ID, mk.Circle})
		}
	}
	for _, s := range append(append([]Spot(nil), m.SpawnPoints...), m.RespawnPoints...) {
		rings = append(rings, ring{s.ID, s.Circle})
	}
	walls := town01WallBlockers(m)
	if len(walls) != len(town01WallIDs) {
		t.Fatalf("town01 has %d wall blockers, want %d", len(walls), len(town01WallIDs))
	}
	for _, w := range walls {
		b := polyBox(w.Polygon)
		for _, r := range rings {
			d := b.dist(mpt(r.c.C)) - metres(r.c.R)
			if d < wallKeepM && !town01WallExempt[[2]string{w.ID, r.id}] {
				t.Errorf("%s is %.2f m from %s (not an exempt pair)", w.ID, d, r.id)
			}
		}
	}
}

func blockedAt(m *Map, p Pt) bool {
	for _, b := range m.Blockers {
		if rgeom.InsideOrOn(b.Polygon, p) {
			return true
		}
	}
	return false
}

// gapAlong walks the wall line from the point nearest the gate both ways
// until it meets a blocker; it returns the two ends (mm along the axis),
// ok false when one side never meets one inside the map.
func gapAlong(m *Map, fixed, from int64, vertical bool) (lo, hi int64, ok bool) {
	at := func(v int64) Pt {
		if vertical {
			return pt(fixed, v)
		}
		return pt(v, fixed)
	}
	const step = 50
	lo, hi = from, from
	for lo > 0 && !blockedAt(m, at(lo)) {
		lo -= step
	}
	for hi < m.Size.X && !blockedAt(m, at(hi)) {
		hi += step
	}
	return lo, hi, lo > 0 && hi < m.Size.X && hi-lo > 2*step
}

func TestTown01GateGaps(t *testing.T) {
	m := town01Map(t)
	byID := markerByID(m)
	for _, g := range []struct {
		gate     string
		fixed    int64 // the wall line: y for a south wall, x for the east wall
		vertical bool
	}{{"gate_sh_qh", 18000, false}, {"gate_sh_bs", 156000, true}, {"gate_sh_cy", 18000, false}} {
		c := byID[g.gate].Circle
		from := c.C.X
		if g.vertical {
			from = c.C.Y
		}
		lo, hi, ok := gapAlong(m, g.fixed, from, g.vertical)
		if blockedAt(m, pt(c.C.X, c.C.Y)) || !ok {
			t.Errorf("%s: no blocker gap in the wall", g.gate)
			continue
		}
		for _, v := range []int64{lo, hi} {
			end := pt(v, g.fixed)
			if g.vertical {
				end = pt(g.fixed, v)
			}
			if rgeom.Dist2(end, c.C) > c.R*c.R {
				t.Errorf("%s: gap end %v lies outside the gate circle", g.gate, end)
			}
		}
	}
	for x := int64(70000); x <= 90000; x += 50 {
		if !blockedAt(m, pt(x, 156500)) {
			t.Errorf("Kunlun gate is not sealed at x %d mm", x)
			break
		}
	}
}

// 城内无 <2.5 m 死缝: on a 0.25 m grid inside the wall outline, every free
// cell must be covered by some 2.5 m disk that fits in free space; any
// connected uncovered patch of 1.5 m² or more fails. Prop blockers (P2-D18:
// houses, stalls, alley portals, function buildings) count.
func TestTown01NoNarrowSlits(t *testing.T) {
	checkNoSlits(t, solidMap(t, "town01"), town01WallOutline)
}

// P2-D18: the same rule inside the w01 camp fence, with the fence, tents,
// shed, supplies and campfire blocking.
func TestW01CampNoNarrowSlits(t *testing.T) {
	checkNoSlits(t, solidMap(t, "w01"), w01FenceOutline)
}

func checkNoSlits(t *testing.T, m *Map, outline [][2]float64) {
	t.Helper()
	n := int(metres(m.Size.X) / slitGridM)
	free := slitFree(m, n, outline)
	r := int(slitBodyM / 2 / slitGridM)
	var disk [][2]int
	for dx := -r; dx <= r; dx++ {
		for dy := -r; dy <= r; dy++ {
			if dx*dx+dy*dy <= r*r {
				disk = append(disk, [2]int{dx, dy})
			}
		}
	}
	fit := make([]bool, n*n)
	for i := 0; i < n; i++ {
		for j := 0; j < n; j++ {
			fit[i*n+j] = allFree(free, n, i, j, disk)
		}
	}
	cover := make([]bool, n*n)
	for i := 0; i < n; i++ {
		for j := 0; j < n; j++ {
			if !fit[i*n+j] {
				continue
			}
			for _, d := range disk {
				if x, y := i+d[0], j+d[1]; x >= 0 && y >= 0 && x < n && y < n {
					cover[x*n+y] = true
				}
			}
		}
	}
	slit := make([]bool, n*n)
	for k := range slit {
		slit[k] = free[k] && !cover[k]
	}
	for _, c := range components(slit, n) {
		if area := float64(c.cells) * slitGridM * slitGridM; area >= slitMaxArea {
			t.Errorf("%s: narrow slit %.1f m² near (%.1f, %.1f)", m.ID, area, float64(c.i)*slitGridM, float64(c.j)*slitGridM)
		}
	}
}

// slitFree marks the grid cells (centre points) inside the outline and
// strictly outside every blocker.
func slitFree(m *Map, n int, outline [][2]float64) []bool {
	type poly struct {
		b  box
		pm [][2]float64
	}
	var polys []poly
	for _, b := range m.Blockers {
		polys = append(polys, poly{polyBox(b.Polygon), metrePoly(b.Polygon)})
	}
	free := make([]bool, n*n)
	for i := 0; i < n; i++ {
		for j := 0; j < n; j++ {
			p := [2]float64{(float64(i) + 0.5) * slitGridM, (float64(j) + 0.5) * slitGridM}
			if !inPolygon(outline, p) {
				continue
			}
			ok := true
			for _, q := range polys {
				if q.b.dist(p) == 0 && inPolygon(q.pm, p) {
					ok = false
					break
				}
			}
			free[i*n+j] = ok
		}
	}
	return free
}

func allFree(free []bool, n, i, j int, disk [][2]int) bool {
	for _, d := range disk {
		x, y := i+d[0], j+d[1]
		if x < 0 || y < 0 || x >= n || y >= n || !free[x*n+y] {
			return false
		}
	}
	return true
}

type component struct{ i, j, cells int }

// components labels 4-connected true cells.
func components(cells []bool, n int) []component {
	seen := make([]bool, len(cells))
	var out []component
	for k, on := range cells {
		if !on || seen[k] {
			continue
		}
		c := component{i: k / n, j: k % n}
		stack := []int{k}
		seen[k] = true
		for len(stack) > 0 {
			cur := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			c.cells++
			i, j := cur/n, cur%n
			for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				x, y := i+d[0], j+d[1]
				if nb := x*n + y; x >= 0 && y >= 0 && x < n && y < n && cells[nb] && !seen[nb] {
					seen[nb] = true
					stack = append(stack, nb)
				}
			}
		}
		out = append(out, c)
	}
	return out
}

// Street ground ends inside the gate openings (frontend report 2026-12-17:
// the south-east street ran past the gate to the map edge): every point of
// every street band (centre line ± width/2, the end included) lies inside
// the wall outline.
func TestTown01StreetsStayInsideWalls(t *testing.T) {
	const stepM = 0.05
	for _, s := range town01Streets(t, town01Map(t)) {
		half := metres(s.Width) / 2
		for i := 0; i+1 < len(s.Points); i++ {
			a, b := mpt(s.Points[i]), mpt(s.Points[i+1])
			n := int(math.Ceil(math.Hypot(b[0]-a[0], b[1]-a[1]) / stepM))
			for k := 0; k <= n; k++ {
				f := float64(k) / float64(n)
				p := [2]float64{a[0] + (b[0]-a[0])*f, a[1] + (b[1]-a[1])*f}
				if !inPolygon(town01WallOutline, p) || outlineDist(p) < half-1e-6 {
					t.Errorf("street band from %v (width %.1f m) leaves the wall outline near (%.2f, %.2f)",
						mpt(s.Points[0]), 2*half, p[0], p[1])
					break
				}
			}
		}
	}
}

// outlineDist is the distance from p to the wall outline's edges.
func outlineDist(p [2]float64) float64 {
	d := math.Inf(1)
	for i, a := range town01WallOutline {
		d = math.Min(d, segPointDist(a, town01WallOutline[(i+1)%len(town01WallOutline)], p))
	}
	return d
}
