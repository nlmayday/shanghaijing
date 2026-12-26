package mapbake

import (
	"math"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapsrc"
	rgeom "github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// P2-D18 on the real maps: w01 camp fences, tents, shed, supplies and
// campfire block; town01 houses, stalls, alley portals and the ten function
// buildings block. The camp fence does not leak except through its four
// road gaps, everything that matters is reachable from the map spawn for a
// body of the game's collision radius, no walkable pocket is sealed off and
// no slit narrower than 2.5 m is left inside the camp fence or the city wall.

const (
	bodyRadiusSet = "WORLD-RUNTIME-V1"
	bodyRadiusKey = "world_runtime.body_radius_m"
	reachGridM    = 0.25
	targetTolM    = 1.0 // a point target is reached by a reachable cell this close
)

var w01BlockingArt = map[string]bool{
	"ENV_W01CAMP_FENCESTRAIGHT_LANDMARK_V001": true, "ENV_W01CAMP_FENCECORNER_LANDMARK_V001": true,
	"ENV_W01CAMP_TENTA_LANDMARK_V001": true, "ENV_W01CAMP_TENTB_LANDMARK_V001": true,
	"ENV_W01CAMP_SERVICESHED_LANDMARK_V001": true, "ENV_W01CAMP_SUPPLIES_LANDMARK_V001": true,
	"ENV_W01CAMP_CAMPFIRE_LANDMARK_V001": true,
}

var town01BlockingArt = map[string]bool{
	"ENV_TOWN01_HOUSELOW_LANDMARK_V001": true, "ENV_TOWN01_HOUSEDEEP_LANDMARK_V001": true,
	"ENV_TOWN01_STALLPLAIN_LANDMARK_V001": true, "ENV_TOWN01_STALLCLOTH_LANDMARK_V001": true,
	"ENV_TOWN01_ALLEYPORTAL_LANDMARK_V001":  true,
	"ENV_TOWN01_HISTORYSTELE_LANDMARK_V001": true, "ENV_TOWN01_ACADEMY_LANDMARK_V001": true,
	"ENV_TOWN01_COUNCIL_LANDMARK_V001": true, "ENV_TOWN01_OBSERVATORY_LANDMARK_V001": true,
	"ENV_TOWN01_MARKETENTRY_LANDMARK_V001": true, "ENV_TOWN01_WAREHOUSE_LANDMARK_V001": true,
	"ENV_TOWN01_FORGE_LANDMARK_V001": true, "ENV_TOWN01_TRANSPORT_LANDMARK_V001": true,
	"ENV_TOWN01_GUILDREGISTER_LANDMARK_V001": true, "ENV_TOWN01_TIANQUEENTRY_LANDMARK_V001": true,
}

// w01FenceGap is a designed road gap in the camp fence: the fence line
// between a and b stays open.
type w01FenceGap struct {
	name string
	a, b [2]float64
}

var w01FenceGaps = []w01FenceGap{
	{"west post road", [2]float64{10, 34}, [2]float64{10, 44}},
	{"north lane", [2]float64{26, 48}, [2]float64{36, 48}},
	{"east dirt road", [2]float64{48, 30}, [2]float64{48, 40}},
	{"south workshop lane", [2]float64{26, 10}, [2]float64{36, 10}},
}

// propFillPrefix starts the ids of the fillers that close slits left by
// solid props (README §2.7): they hide behind the art, so the client does
// not draw them as rock (like prop:*).
const propFillPrefix = "pfill_"

// w01CampFillIDs are the camp fillers (pfill_qh_*): with the tents, shed
// and supplies solid, the gaps under 2.5 m between them and the fence are
// filled (no dead slit inside the camp).
var w01CampFillIDs = []string{"tent_sw", "supplies_sw", "tent_nw", "ne_n", "ne_e", "shed", "tent_shop"}

// town01PropFillIDs are the town fillers for the solid props
// (pfill_sh_*): house–courtyard, house–house and market–house gaps
// under 2.5 m are filled.
var town01PropFillIDs = []string{"house24", "house25", "market", "house27"}

// w01FenceOutline is the fence line around the camp.
var w01FenceOutline = [][2]float64{{10, 10}, {48, 10}, {48, 48}, {10, 48}}

var repoFP struct {
	once sync.Once
	fp   Footprints
	err  error
}

func repoFootprints(t testing.TB) Footprints {
	t.Helper()
	repoFP.once.Do(func() {
		repoFP.fp, repoFP.err = ParseFootprints(readFile(t, filepath.Join(mapsRoot, mapsrc.FootprintsFile)))
	})
	if repoFP.err != nil {
		t.Fatal(repoFP.err)
	}
	return repoFP.fp
}

// solidMap is the parsed repository map with the prop blockers folded in,
// as the bake sees it.
func solidMap(t *testing.T, id string) *Map {
	t.Helper()
	m := mustParse(t, string(readFile(t, filepath.Join(mapsRoot, id, "map.yaml"))))
	if err := addPropBlockers(m, repoFootprints(t)); err != nil {
		t.Fatal(err)
	}
	return m
}

func bodyRadiusMM(t *testing.T) int64 {
	t.Helper()
	ps, ok := repoSnapshot(t).ParamSet(bodyRadiusSet)
	if !ok {
		t.Fatalf("parameter set %s missing", bodyRadiusSet)
	}
	p, ok := ps.Params[bodyRadiusKey]
	if !ok {
		t.Fatalf("%s: %s missing", bodyRadiusSet, bodyRadiusKey)
	}
	mm, ok := mapsrc.MM(p.Value)
	if !ok || mm <= 0 {
		t.Fatalf("%s = %v, want a positive metre value", bodyRadiusKey, p.Value)
	}
	return mm
}

func propBlockerIDs(ids []bakedID) []string {
	var out []string
	for _, b := range ids {
		if strings.HasPrefix(b.ID, propBlockerPrefix) {
			out = append(out, b.ID)
		}
	}
	return out
}

// wantPropIDs are prop:<id> for every prop with blocking art and, for
// town01, every enabled marker with blocking art.
func wantPropIDs(m *Map, art map[string]bool) []string {
	var out []string
	for _, p := range m.Props {
		if art[p.ArtID] {
			out = append(out, propBlockerPrefix+p.ID)
		}
	}
	for _, mk := range m.Markers {
		if mk.Enabled && art[mk.ArtID] {
			out = append(out, propBlockerPrefix+mk.ID)
		}
	}
	sort.Strings(out)
	return out
}

func TestW01PropBlockers(t *testing.T) {
	b := bakeW01(t)
	if b.Navmesh != 3 {
		t.Errorf("w01 navmesh_version %d, want 3 (prop blockers are geometry)", b.Navmesh)
	}
	m := w01Map(t)
	got, want := propBlockerIDs(b.Blockers), wantPropIDs(m, w01BlockingArt)
	if len(want) != 41 || strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("w01 prop blockers (%d) %v\nwant (41) %v", len(got), got, want)
	}
	if n := len(b.Blockers) - len(got); n != 5+len(w01CampFillIDs) {
		t.Errorf("w01 has %d source blockers, want %d (5 cliffs and the camp fillers)", n, 5+len(w01CampFillIDs))
	}
	var fills []string
	for _, s := range w01CampFillIDs {
		fills = append(fills, propFillPrefix+"qh_"+s)
	}
	hasIDs(t, "w01", b, fills...)
}

func TestTown01PropBlockers(t *testing.T) {
	b := bakeRepoMap(t, "town01")
	m := town01Map(t)
	got, want := propBlockerIDs(b.Blockers), wantPropIDs(m, town01BlockingArt)
	if len(want) != 47 || strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("town01 prop blockers (%d) %v\nwant (47) %v", len(got), got, want)
	}
	var fills []string
	for _, s := range town01PropFillIDs {
		fills = append(fills, propFillPrefix+"sh_"+s)
	}
	hasIDs(t, "town01", b, fills...)
	// The function buildings block exactly the plan's footprints (anchor
	// offsets included).
	solid := solidMap(t, "town01")
	byID := map[string][]Pt{}
	for _, bl := range solid.Blockers {
		byID[bl.ID] = bl.Polygon
	}
	for _, p := range town01Buildings(t, m) {
		poly, ok := byID[propBlockerPrefix+p.id]
		if !town01BlockingArt[p.art] {
			if ok {
				t.Errorf("%s (%s) blocks", p.id, p.art)
			}
			continue
		}
		if pb := polyBox(poly); !ok || len(poly) != 4 || !nearBox(pb, p.b) {
			t.Errorf("%s blocks %v, want the footprint %v", p.id, pb, p.b)
		}
	}
}

func nearBox(a, b box) bool {
	const eps = 1e-6
	d := func(x, y float64) bool { return x-y < eps && y-x < eps }
	return d(a.x0, b.x0) && d(a.y0, b.y0) && d(a.x1, b.x1) && d(a.y1, b.y1)
}

// Every footprint row is used by some map (no dead rows).
func TestFootprintRowsUsed(t *testing.T) {
	used := map[string]bool{}
	for _, id := range []string{"w01", "w02", "w03", "town01"} {
		m := mustParse(t, string(readFile(t, filepath.Join(mapsRoot, id, "map.yaml"))))
		for _, p := range m.Props {
			used[p.ArtID] = true
		}
		for _, mk := range m.Markers {
			used[mk.ArtID] = true
		}
	}
	for art := range repoFootprints(t) {
		if !used[art] {
			t.Errorf("footprint %s is used by no map", art)
		}
	}
}

// ---- body grid: 0.25 m cells, free when a body of radius r fits ----

type bodyGrid struct {
	n    [2]int // columns (east), rows (north)
	step float64
	free []bool
}

func newBodyGrid(m *Map, r int64) *bodyGrid {
	g := &bodyGrid{n: [2]int{int(metres(m.Size.X) / reachGridM), int(metres(m.Size.Y) / reachGridM)}, step: reachGridM}
	g.free = make([]bool, g.n[0]*g.n[1])
	rm := metres(r)
	for i := range g.free {
		p := g.centre(i)
		g.free[i] = p[0] >= rm && p[1] >= rm && p[0] <= metres(m.Size.X)-rm && p[1] <= metres(m.Size.Y)-rm
	}
	for _, b := range m.Blockers {
		bb := polyBox(b.Polygon).margin(rm)
		pm := metrePoly(b.Polygon)
		for c := max(0, int(bb.x0/reachGridM)); c <= min(g.n[0]-1, int(bb.x1/reachGridM)); c++ {
			for r0 := max(0, int(bb.y0/reachGridM)); r0 <= min(g.n[1]-1, int(bb.y1/reachGridM)); r0++ {
				i := r0*g.n[0] + c
				if g.free[i] && polyNear(pm, g.centre(i), rm) {
					g.free[i] = false
				}
			}
		}
	}
	return g
}

// polyNear: p is inside the polygon or closer than r to its boundary.
func polyNear(pm [][2]float64, p [2]float64, r float64) bool {
	if inPolygon(pm, p) {
		return true
	}
	for i := range pm {
		if segPointDist(pm[i], pm[(i+1)%len(pm)], p) < r {
			return true
		}
	}
	return false
}

func (g *bodyGrid) centre(i int) [2]float64 {
	return [2]float64{(float64(i%g.n[0]) + 0.5) * g.step, (float64(i/g.n[0]) + 0.5) * g.step}
}

// flood marks the 4-connected free cells reachable from the free cell
// nearest to start (within targetTolM).
func (g *bodyGrid) flood(t *testing.T, start [2]float64) []bool {
	t.Helper()
	s := g.nearestFree(start, targetTolM)
	if s < 0 {
		t.Fatalf("no free cell within %.1f m of the start %v", targetTolM, start)
	}
	seen := make([]bool, len(g.free))
	seen[s] = true
	stack := []int{s}
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		c, r := cur%g.n[0], cur/g.n[0]
		for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			x, y := c+d[0], r+d[1]
			if x < 0 || y < 0 || x >= g.n[0] || y >= g.n[1] {
				continue
			}
			if nb := y*g.n[0] + x; g.free[nb] && !seen[nb] {
				seen[nb] = true
				stack = append(stack, nb)
			}
		}
	}
	return seen
}

func (g *bodyGrid) nearestFree(p [2]float64, tol float64) int {
	best, bd := -1, tol
	k := int(tol/g.step) + 1
	c0, r0 := int(p[0]/g.step), int(p[1]/g.step)
	for c := c0 - k; c <= c0+k; c++ {
		for r := r0 - k; r <= r0+k; r++ {
			if c < 0 || r < 0 || c >= g.n[0] || r >= g.n[1] || !g.free[r*g.n[0]+c] {
				continue
			}
			q := g.centre(r*g.n[0] + c)
			if d := dist2(p, q); d <= bd*bd {
				best, bd = r*g.n[0]+c, math.Sqrt(d)
			}
		}
	}
	return best
}

// reachedNear: some reached cell lies within tol of p.
func (g *bodyGrid) reachedNear(seen []bool, p [2]float64, tol float64) bool {
	k := int(tol/g.step) + 1
	c0, r0 := int(p[0]/g.step), int(p[1]/g.step)
	for c := c0 - k; c <= c0+k; c++ {
		for r := r0 - k; r <= r0+k; r++ {
			if c >= 0 && r >= 0 && c < g.n[0] && r < g.n[1] && seen[r*g.n[0]+c] && dist2(p, g.centre(r*g.n[0]+c)) <= tol*tol {
				return true
			}
		}
	}
	return false
}

// boxReached: the box has free cells and every one of them is reached.
func (g *bodyGrid) boxReached(seen []bool, b box) (free, missed int) {
	for c := int(b.x0 / g.step); c <= int(b.x1/g.step); c++ {
		for r := int(b.y0 / g.step); r <= int(b.y1/g.step); r++ {
			if c < 0 || r < 0 || c >= g.n[0] || r >= g.n[1] {
				continue
			}
			i := r*g.n[0] + c
			if p := g.centre(i); p[0] < b.x0 || p[0] > b.x1 || p[1] < b.y0 || p[1] > b.y1 || !g.free[i] {
				continue
			}
			free++
			if !seen[i] {
				missed++
			}
		}
	}
	return free, missed
}

func dist2(a, b [2]float64) float64 {
	dx, dy := a[0]-b[0], a[1]-b[1]
	return dx*dx + dy*dy
}

type reachTarget struct {
	name string
	at   [2]float64
	tol  float64
}

func checkReach(t *testing.T, mapID string, g *bodyGrid, seen []bool, targets []reachTarget) {
	t.Helper()
	for _, tg := range targets {
		if !g.reachedNear(seen, tg.at, tg.tol) {
			t.Errorf("%s: %s at %v is not reachable from the spawn", mapID, tg.name, tg.at)
		}
	}
}

func circleTargets(m *Map, markerTypes map[string]bool) []reachTarget {
	var out []reachTarget
	for _, mk := range m.Markers {
		if markerTypes[mk.Type] {
			out = append(out, reachTarget{mk.ID, mpt(mk.Circle.C), max(metres(mk.Circle.R), targetTolM)})
		}
	}
	for _, s := range append(append([]Spot(nil), m.SpawnPoints...), m.RespawnPoints...) {
		out = append(out, reachTarget{s.ID, mpt(s.Circle.C), max(metres(s.Circle.R), targetTolM)})
	}
	return out
}

func TestW01ReachableFromSpawn(t *testing.T) {
	m := solidMap(t, "w01")
	g := newBodyGrid(m, bodyRadiusMM(t))
	seen := g.flood(t, mpt(m.SpawnPoints[0].Circle.C))
	targets := circleTargets(m, map[string]bool{"NPC": true, "GATE": true})
	for i, mo := range w01Mouths {
		targets = append(targets, reachTarget{"camp road mouth " + string(rune('1'+i)), mo, targetTolM})
	}
	for _, p := range m.Props {
		if p.ArtID == "ENV_FIELD_CAMPTRANSIT_LANDMARK_V001" {
			targets = append(targets, reachTarget{"transit plate " + p.ID, mpt(p.At), 1.5})
		}
	}
	checkReach(t, "w01", g, seen, targets)
	for id, sq := range w01ClearSquares(t, m) {
		if free, missed := g.boxReached(seen, sq); free == 0 || missed > 0 {
			t.Errorf("w01: clear square in front of %s: %d free cells, %d not reachable", id, free, missed)
		}
	}
}

func TestTown01ReachableFromSpawn(t *testing.T) {
	m := solidMap(t, "town01")
	g := newBodyGrid(m, bodyRadiusMM(t))
	seen := g.flood(t, mpt(m.SpawnPoints[0].Circle.C))
	checkReach(t, "town01", g, seen, circleTargets(m, map[string]bool{"NPC": true, "GATE": true}))
	for name, sq := range town01Clears {
		if free, missed := g.boxReached(seen, sq); free == 0 || missed > 0 {
			t.Errorf("town01: %s door clear: %d free cells, %d not reachable", name, free, missed)
		}
	}
}

// No sealed pocket: inside the region every free cell (for the body and for
// a point walker, which is how the server moves) is connected to the spawn.
func checkNoPockets(t *testing.T, mapID string, m *Map, region [][2]float64) {
	t.Helper()
	for _, r := range []int64{0, bodyRadiusMM(t)} {
		g := newBodyGrid(m, r)
		seen := g.flood(t, mpt(m.SpawnPoints[0].Circle.C))
		var pocket []int
		for i, f := range g.free {
			if f && !seen[i] && inPolygon(region, g.centre(i)) {
				pocket = append(pocket, i)
			}
		}
		if len(pocket) > 0 {
			t.Errorf("%s (radius %d mm): %d walkable cells sealed off from the spawn, first near %v",
				mapID, r, len(pocket), g.centre(pocket[0]))
		}
	}
}

func TestW01CampNoSealedPockets(t *testing.T) {
	checkNoPockets(t, "w01", solidMap(t, "w01"), w01FenceOutline)
}

func TestTown01NoSealedPockets(t *testing.T) {
	checkNoPockets(t, "town01", solidMap(t, "town01"), town01WallOutline)
}

// The camp fence does not leak: with the four designed gaps plugged, a
// point walker on a 0.25 m grid (steps checked with the server's segment
// rule) cannot get from the spawn to outside the fence; and each gap stays
// open along the fence line for its designed width.
func TestW01CampFenceDoesNotLeak(t *testing.T) {
	m := solidMap(t, "w01")
	for _, gp := range w01FenceGaps {
		a, b := mmPt(gp.a), mmPt(gp.b)
		// plug: the gap thickened 1 m across the fence line
		var poly []Pt
		if a.X == b.X {
			poly = rectPoly(a.X-500, min(a.Y, b.Y), a.X+500, max(a.Y, b.Y))
		} else {
			poly = rectPoly(min(a.X, b.X), a.Y-500, max(a.X, b.X), a.Y+500)
		}
		m.Blockers = append(m.Blockers, Blocker{ID: "plug " + gp.name, Polygon: poly})
	}
	g := newGeom(m)
	const step = 250
	lo, hi := int64(4000), int64(54000)
	n := int((hi - lo) / step)
	at := func(c, r int) Pt { return pt(lo+int64(c)*step+step/2, lo+int64(r)*step+step/2) }
	start := m.SpawnPoints[0].Circle.C
	sc, sr := int((start.X-lo)/step), int((start.Y-lo)/step)
	seen := make([]bool, n*n)
	seen[sr*n+sc] = true
	stack := []int{sr*n + sc}
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		c, r := cur%n, cur/n
		p := at(c, r)
		if p.X < 9500 || p.Y < 9500 || p.X > 48500 || p.Y > 48500 {
			t.Fatalf("w01 camp fence leaks: a walker reaches %v outside the fence", mpt(p))
		}
		for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			x, y := c+d[0], r+d[1]
			if x < 0 || y < 0 || x >= n || y >= n || seen[y*n+x] || g.blocked(p, at(x, y)) {
				continue
			}
			seen[y*n+x] = true
			stack = append(stack, y*n+x)
		}
	}
	open := newGeom(solidMap(t, "w01"))
	for _, gp := range w01FenceGaps {
		a, b := mmPt(gp.a), mmPt(gp.b)
		mid := pt((a.X+b.X)/2, (a.Y+b.Y)/2)
		w := openWidth(open, mid, a.X == b.X)
		// standable excludes the strip ends themselves: allow one 50 mm step each side
		if want := isqrt(rgeom.Dist2(a, b)); w < want-100 {
			t.Errorf("w01 %s gap is %d mm open along the fence, want %d", gp.name, w, want)
		}
	}
}

func mmPt(p [2]float64) Pt { return pt(int64(p[0]*1000+0.5), int64(p[1]*1000+0.5)) }

// openWidth walks along the fence line from mid both ways in 50 mm steps
// while the point stays standable.
func openWidth(g *geom, mid Pt, vertical bool) int64 {
	const s = 50
	along := func(d int64) Pt {
		if vertical {
			return pt(mid.X, mid.Y+d)
		}
		return pt(mid.X+d, mid.Y)
	}
	var lo, hi int64
	for g.standable(along(lo - s)) {
		lo -= s
	}
	for g.standable(along(hi + s)) {
		hi += s
	}
	return hi - lo
}

func isqrt(v int64) int64 { return int64(math.Round(math.Sqrt(float64(v)))) }
