package mapbake

import (
	"encoding/json"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// P2-D17 山海城 town01 complete layout (controller's reviewed plan,
// 2026-12-17): city walls and their blockers, wall fillers, props (gates,
// houses, lanterns, stalls, trees, alleys, wall pieces), four function
// points moved off the ring street (ISS row), NPC stands facing the camera,
// city paving materials. The art footprints (east × north metres), heights
// and anchor offsets (footprint centre = anchor + offset) are the plan's
// ART table, taken from art/map_landmarks/BATCH.md and the landmark fits.

type townArt struct{ e, n, h, ox, oy float64 }

var town01Art = map[string]townArt{
	"ENV_TOWN01_HISTORYSTELE_LANDMARK_V001":      {5.6, 4.8, 6.5, 0, 0},
	"ENV_TOWN01_ACADEMY_LANDMARK_V001":           {10, 8, 6.2, 0, 0},
	"ENV_TOWN01_COUNCIL_LANDMARK_V001":           {12, 11, 6.8, 0, 0},
	"ENV_TOWN01_OBSERVATORY_LANDMARK_V001":       {9, 8, 5.6, 0, 0},
	"ENV_TOWN01_REVIVALSEAL_LANDMARK_V001":       {5, 5, 0.52, 0, 0},
	"ENV_TOWN01_MARKETENTRY_LANDMARK_V001":       {7, 4, 4.4, 0, 2},
	"ENV_TOWN01_WAREHOUSE_LANDMARK_V001":         {8, 6, 4.4, 0, 3},
	"ENV_TOWN01_FORGE_LANDMARK_V001":             {7, 5, 3.9, -3.5, 0},
	"ENV_TOWN01_TRANSPORT_LANDMARK_V001":         {5.5, 5, 2.35, -2.75, 0},
	"ENV_TOWN01_GUILDREGISTER_LANDMARK_V001":     {5, 3.5, 2.65, -2.5, 0},
	"ENV_TOWN01_TIANQUEENTRY_LANDMARK_V001":      {8, 6, 5.1, 4, 0},
	"ENV_TOWN01_HOUSELOW_LANDMARK_V001":          {6, 4.5, 4, 0, 0},
	"ENV_TOWN01_HOUSEDEEP_LANDMARK_V001":         {8, 7, 5.6, 0, 0},
	"ENV_TOWN01_STALLPLAIN_LANDMARK_V001":        {2.8, 2.35, 2, 0, 0},
	"ENV_TOWN01_STALLCLOTH_LANDMARK_V001":        {3.5, 2.8, 2.5, 0, 0},
	"ENV_TOWN01_ALLEYPORTAL_LANDMARK_V001":       {3.5, 1.8, 3.25, 0, 0},
	"ENV_TOWN01_STREETLANTERN_LANDMARK_V001":     {0.7, 0.7, 2.5, 0, 0},
	"ENV_TOWN01SET_COURTYARDPINE_LANDMARK_V001":  {3.9, 3.3, 4.25, 0, 0},
	"ENV_TOWN01SET_SHADETREE_LANDMARK_V001":      {5.5, 4.6, 5.6, 0, 0},
	"ENV_TOWN01SET_PLANTERCLUSTER_LANDMARK_V001": {2.9, 1.9, 0.95, 0, 0},
	"ENV_GATESHQH_DEFAULT_LANDMARK_V001":         {10, 4, 6.5, 0, 0},
	"ENV_GATESHBS_DEFAULT_LANDMARK_V001":         {4, 10, 6.5, 0, 0},
	"ENV_GATESHCY_DEFAULT_LANDMARK_V001":         {10, 4, 6.5, 0, 0},
	"ENV_GATESHKUNLUN_DEFAULT_LANDMARK_V001":     {12, 5, 8, 0, 0},
	artWallStraight:                              {4, 1.2, 2.5, 0, 0},
	"ENV_TOWN01WALL_CORNER_LANDMARK_V001":        {3, 3, 2.5, 0, 0},
	"ENV_TOWN01WALL_CORNERES_LANDMARK_V001":      {3, 3, 2.5, 0, 0},
	"ENV_TOWN01WALL_CORNERWS_LANDMARK_V001":      {3, 3, 2.5, 0, 0},
	"ENV_TOWN01WALL_CORNERWN_LANDMARK_V001":      {3, 3, 2.5, 0, 0},
	"ENV_TOWN01WALL_END_LANDMARK_V001":           {2, 1.2, 2.5, 0, 0},
	"ENV_TOWN01WALL_ENDE_LANDMARK_V001":          {2, 1.2, 2.5, 0, 0},
}

const artWallStraight = "ENV_TOWN01WALL_STRAIGHT_LANDMARK_V001"

// town01Clears are the 6 × 6 m clear squares in front of the service doors
// (x0, y0, x1, y1).
var town01Clears = map[string]box{
	"market": {106.5, 91.5, 112.5, 97.5}, "warehouse": {99.5, 63.5, 105.5, 69.5}, "forge": {51, 60, 57, 66},
	"transport": {80, 41, 86, 47}, "guild": {51.5, 93.5, 57.5, 99.5}, "tianque": {124, 127, 130, 133},
	"academy": {55, 108, 61, 114}, "council": {99, 106.5, 105, 112.5}, "observatory": {77, 126, 83, 132},
	"stele": {77, 95.6, 83, 101.6},
}

var (
	town01Plaza   = [2]float64{80, 80}
	town01WallIDs = []string{"s_cy_e", "s_bastion_w", "s_bastion", "s_bastion_e", "s_qh_w", "s_qh_e", "e_s", "e_n",
		"n_e", "n_kunlun", "n_w", "w", "s_cy_w"}
	town01FillIDs = []string{"w_3", "w_5", "n_5", "n_6", "e_4", "s_1", "s_2"}
)

const (
	town01PlazaR = 16.0
	tallM        = 1.5 // a piece this tall hides an NPC standing behind it
)

func town01Map(t *testing.T) *Map {
	t.Helper()
	return mustParse(t, string(readFile(t, filepath.Join(mapsRoot, "town01", "map.yaml"))))
}

// artBox is the footprint of a piece of art anchored at (x, y); a mirrored
// piece swaps the two axes.
func artBox(t *testing.T, art string, at [2]float64, mirror bool) box {
	t.Helper()
	a, ok := town01Art[art]
	if !ok {
		t.Fatalf("art %s has no footprint in the town01 art table", art)
	}
	e, n := a.e, a.n
	if mirror {
		e, n = n, e
	}
	cx, cy := at[0]+a.ox, at[1]+a.oy
	return box{cx - e/2, cy - n/2, cx + e/2, cy + n/2}
}

type townPiece struct {
	id, art string
	b       box
}

// town01Buildings are the function-point landmarks (and the closed Kunlun
// gate) with their footprints.
func town01Buildings(t *testing.T, m *Map) []townPiece {
	var out []townPiece
	for _, mk := range m.Markers {
		if mk.Type == "LANDMARK" && mk.ArtID != "" {
			out = append(out, townPiece{mk.ID, mk.ArtID, artBox(t, mk.ArtID, mpt(mk.Circle.C), false)})
		}
	}
	return out
}

func town01Props(t *testing.T, m *Map) []townPiece {
	out := make([]townPiece, 0, len(m.Props))
	for _, p := range m.Props {
		out = append(out, townPiece{p.ID, p.ArtID, artBox(t, p.ArtID, mpt(p.At), p.Mirror)})
	}
	return out
}

func isWallArt(art string) bool { return strings.HasPrefix(art, "ENV_TOWN01WALL_") }
func isGateArt(art string) bool { return strings.HasPrefix(art, "ENV_GATESH") }
func isBandArt(art string) bool {
	return strings.Contains(art, "_HOUSE") || strings.Contains(art, "SHADETREE") || strings.Contains(art, "COURTYARDPINE") || strings.Contains(art, "ALLEYPORTAL")
}
func (b box) margin(m float64) box { return box{b.x0 - m, b.y0 - m, b.x1 + m, b.y1 + m} }

func polyBox(poly []Pt) box {
	b := box{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
	for _, p := range poly {
		x, y := metres(p.X), metres(p.Y)
		b = box{math.Min(b.x0, x), math.Min(b.y0, y), math.Max(b.x1, x), math.Max(b.y1, y)}
	}
	return b
}

func town01Streets(t *testing.T, m *Map) []GroundPath {
	var out []GroundPath
	for _, p := range m.Ground.Paths {
		if p.Material == "street" {
			out = append(out, p)
		}
	}
	if len(out) != 6 {
		t.Fatalf("town01 has %d street paths, want 6", len(out))
	}
	return out
}

// streetDist is the smallest distance from the box to a street centre line,
// less half the street width when band is set.
func streetDist(b box, streets []GroundPath, band bool) float64 {
	d := math.Inf(1)
	for _, s := range streets {
		half := 0.0
		if band {
			half = metres(s.Width) / 2
		}
		for i := 0; i+1 < len(s.Points); i++ {
			d = math.Min(d, b.segDist(mpt(s.Points[i]), mpt(s.Points[i+1]))-half)
		}
	}
	return d
}

func TestTown01BakeLayout(t *testing.T) {
	b := bakeRepoMap(t, "town01")
	if b.Navmesh != 3 {
		t.Errorf("town01 navmesh_version %d, want 3 (walls, fillers and, P2-D18, prop blockers are geometry)", b.Navmesh)
	}
	straight := 0
	for _, raw := range b.Props {
		var p struct {
			ArtID string `json:"art_id"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			t.Fatal(err)
		}
		if p.ArtID == artWallStraight {
			straight++
		}
	}
	if len(b.Props) != 217 || straight != 139 {
		t.Errorf("town01 bake has %d props (%d straight wall pieces), want 217 (139)", len(b.Props), straight)
	}
	var ids []string
	for _, s := range town01WallIDs {
		ids = append(ids, "blk_sh_wall_"+s)
	}
	for _, s := range town01FillIDs {
		ids = append(ids, "blk_sh_fill_"+s)
	}
	hasIDs(t, "town01", b, ids...)
	if n := len(b.Blockers) - len(propBlockerIDs(b.Blockers)); n != 6+len(town01WallIDs)+len(town01FillIDs)+len(town01PropFillIDs) {
		t.Errorf("town01 has %d source blockers, want 30", n)
	}
	for _, mk := range b.Markers {
		if strings.HasPrefix(mk.ID, "deco_") {
			t.Errorf("marker %s: decoration is in props now", mk.ID)
		}
	}
}

func TestTown01Ground(t *testing.T) {
	g := town01Map(t).Ground
	if g == nil || g.Default != "verge" {
		t.Fatalf("town01 ground default: want verge, got %+v", g)
	}
	if n := len(g.Areas); n != 18 || g.Areas[n-1].Material != "plaza" {
		t.Errorf("town01 ground has %d areas, want 6 block + 11 court courtyards then the plaza", n)
	}
	for _, a := range g.Areas[:len(g.Areas)-1] {
		if a.Material != "courtyard" {
			t.Errorf("area material %s, want courtyard", a.Material)
		}
	}
}

func TestTown01NPCStands(t *testing.T) {
	m := town01Map(t)
	type stand struct {
		id string
		at [2]float64
	}
	var npcs []stand
	for _, mk := range m.Markers {
		if mk.Type != "NPC" {
			continue
		}
		s := stand{mk.ID, mpt(mk.Circle.C)}
		npcs = append(npcs, s)
		if f := mk.FacingDeg; f == nil || (*f != 180 && *f != 225 && *f != 270) {
			t.Errorf("%s: facing %s, want 180, 225 or 270 (the camera side)", s.id, facingText(f))
		}
		if d := math.Hypot(s.at[0]-town01Plaza[0], s.at[1]-town01Plaza[1]); d < town01PlazaR+1 {
			t.Errorf("%s is %.2f m from the plaza centre, want ≥ 17", s.id, d)
		}
		for n, c := range town01Clears {
			if c.dist(s.at) < 1 {
				t.Errorf("%s stands in or by the %s door clear", s.id, n)
			}
		}
		for _, bd := range town01Buildings(t, m) {
			if bd.b.dist(s.at) < 1 {
				t.Errorf("%s stands in or by building %s", s.id, bd.id)
			}
		}
		for _, bl := range m.Blockers {
			if polyBox(bl.Polygon).dist(s.at) == 0 && inPolygon(metrePoly(bl.Polygon), s.at) {
				t.Errorf("%s stands in blocker %s", s.id, bl.ID)
			}
		}
	}
	if len(npcs) != 12 {
		t.Fatalf("town01 has %d NPC stands, want 12", len(npcs))
	}
	for i, a := range npcs {
		for _, b := range npcs[i+1:] {
			if d := math.Hypot(a.at[0]-b.at[0], a.at[1]-b.at[1]); d < 4 {
				t.Errorf("%s and %s are %.2f m apart, want ≥ 4", a.id, b.id, d)
			}
		}
		screenDownClear(t, m, a.id, a.at)
	}
}

// screenDownClear: no piece ≥ 1.5 m tall within 3 m nearer the camera
// (smaller x + y) that overlaps the NPC on screen (its x − y range).
func screenDownClear(t *testing.T, m *Map, id string, s [2]float64) {
	t.Helper()
	for _, p := range append(town01Props(t, m), town01Buildings(t, m)...) {
		if town01Art[p.art].h < tallM {
			continue
		}
		cx, cy := (p.b.x0+p.b.x1)/2, (p.b.y0+p.b.y1)/2
		if cx+cy >= s[0]+s[1] || p.b.dist(s) >= keepM {
			continue
		}
		lo, hi := p.b.x0-p.b.y1, p.b.x1-p.b.y0
		if lo-0.5 < s[0]-s[1] && s[0]-s[1] < hi+0.5 {
			t.Errorf("%s: tall %s stands in front within 3 m", id, p.id)
		}
	}
}

func metrePoly(poly []Pt) [][2]float64 {
	out := make([][2]float64, len(poly))
	for i, p := range poly {
		out[i] = mpt(p)
	}
	return out
}

func TestTown01PropsPlacement(t *testing.T) {
	m := town01Map(t)
	streets := town01Streets(t, m)
	var npcs, rings [][2]float64
	var radii []float64
	for _, mk := range m.Markers {
		switch mk.Type {
		case "NPC":
			npcs = append(npcs, mpt(mk.Circle.C))
		case "GATE":
			rings, radii = append(rings, mpt(mk.Circle.C)), append(radii, metres(mk.Circle.R))
		}
	}
	for _, s := range append(append([]Spot(nil), m.SpawnPoints...), m.RespawnPoints...) {
		rings, radii = append(rings, mpt(s.Circle.C)), append(radii, metres(s.Circle.R))
	}
	buildings := town01Buildings(t, m)
	var loose []townPiece
	for _, p := range town01Props(t, m) {
		if !strings.HasPrefix(p.id, "sh_") {
			t.Errorf("prop %s: ids start with sh_", p.id)
		}
		if isWallArt(p.art) || isGateArt(p.art) {
			continue
		}
		loose = append(loose, p)
		propRules(t, m, p, streets, buildings, npcs, rings, radii)
	}
	for i, a := range loose {
		for _, b := range loose[i+1:] {
			if a.b.margin(0.3).overlaps(b.b) {
				t.Errorf("%s overlaps %s", a.id, b.id)
			}
		}
	}
}

func propRules(t *testing.T, m *Map, p townPiece, streets []GroundPath, buildings []townPiece, npcs, rings [][2]float64, radii []float64) {
	t.Helper()
	if p.b.dist(town01Plaza) < town01PlazaR {
		t.Errorf("%s in the plaza (r16)", p.id)
	}
	for n, c := range town01Clears {
		if p.b.overlaps(c) {
			t.Errorf("%s in the %s door clear", p.id, n)
		}
	}
	for _, bd := range buildings {
		if p.b.overlaps(bd.b) {
			t.Errorf("%s overlaps building %s", p.id, bd.id)
		}
	}
	for i, c := range rings {
		if p.b.dist(c) < radii[i] {
			t.Errorf("%s in the gate/spawn circle at %v", p.id, c)
		}
	}
	if isBandArt(p.art) {
		if streetDist(p.b, streets, true) < 0 {
			t.Errorf("%s stands in a street band", p.id)
		}
	} else if streetDist(p.b, streets, false) < 0.5 {
		t.Errorf("%s stands on a street centre line", p.id)
	}
	for _, s := range npcs {
		if p.b.dist(s) < 1.5 {
			t.Errorf("%s within 1.5 m of the NPC at %v", p.id, s)
		}
	}
	for _, bl := range m.Blockers {
		if strings.HasPrefix(bl.ID, "blk_sh_wall_") && p.b.overlaps(polyBox(bl.Polygon).margin(0.5)) {
			t.Errorf("%s touches %s", p.id, bl.ID)
		}
	}
}

func facingText(f *int64) string {
	if f == nil {
		return "missing"
	}
	return strconv.FormatInt(*f, 10)
}
