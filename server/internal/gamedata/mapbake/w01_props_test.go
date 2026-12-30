package mapbake

import (
	"math"
	"strings"
	"testing"
)

// DEC-173 w01 decoration (controller ruling 2026-12-17): the delivered
// Qingqiu art is placed as props (data/maps/README.md §2.6). Footprints
// (east × north metres) and heights are the art specs of
// art/map_landmarks/BATCH.md; a mirrored piece swaps the two axes.

type propSpec struct {
	e, n float64
	low  bool // ground cover or a flat plate: may stand screen-down of an NPC
	camp bool // camp piece: keeps from NPC stands, birth, respawn, road mouths
	gate bool // region exit dressing: stands across its road by design
}

var w01PropArt = map[string]propSpec{
	"ENV_W01CAMP_TENTA_LANDMARK_V001":         {e: 6, n: 4, camp: true},
	"ENV_W01CAMP_TENTB_LANDMARK_V001":         {e: 5, n: 4, camp: true},
	"ENV_W01CAMP_SERVICESHED_LANDMARK_V001":   {e: 6, n: 4, camp: true},
	"ENV_W01CAMP_FENCESTRAIGHT_LANDMARK_V001": {e: 4, n: 0.55, camp: true},
	"ENV_W01CAMP_FENCECORNER_LANDMARK_V001":   {e: 2, n: 2, camp: true},
	"ENV_W01CAMP_CAMPFIRE_LANDMARK_V001":      {e: 2, n: 2, camp: true},
	"ENV_W01CAMP_SUPPLIES_LANDMARK_V001":      {e: 2.8, n: 2, camp: true},
	"ENV_W01SET_PINEA_LANDMARK_V001":          {e: 4.8, n: 3.6},
	"ENV_W01SET_PINEB_LANDMARK_V001":          {e: 4.4, n: 3.8},
	"ENV_W01SET_PALEGRASS_LANDMARK_V001":      {e: 2, n: 1.5, low: true},
	"ENV_W01SET_SCRUB_LANDMARK_V001":          {e: 2.4, n: 2, low: true},
	"ENV_W01SET_ROCKA_LANDMARK_V001":          {e: 3.2, n: 2.7},
	"ENV_W01SET_ROCKB_LANDMARK_V001":          {e: 2.8, n: 2.6},
	"ENV_GATEQHCITY_DEFAULT_LANDMARK_V001":    {e: 7.2, n: 2.4, gate: true},
	"ENV_GATEQHBS_DEFAULT_LANDMARK_V001":      {e: 1.8, n: 6.8, gate: true},
	"ENV_FIELD_CAMPRESPAWN_LANDMARK_V001":     {e: 2.6, n: 2.6, low: true, camp: true},
	"ENV_FIELD_CAMPTRANSIT_LANDMARK_V001":     {e: 1.4, n: 1, camp: true},
}

const (
	artRespawnSeal = "ENV_FIELD_CAMPRESPAWN_LANDMARK_V001"
	artShed        = "ENV_W01CAMP_SERVICESHED_LANDMARK_V001"
	keepM          = 3.0 // camp pieces from NPC stands, birth, respawn, road mouths
	clearM         = 6.0 // clear square in front of a service entry
)

// w01Mouths are where the camp roads leave the fence ring: the west post
// road (gate_qh_city), the north lane, the east dirt road and the south
// workshop lane (ground.areas and paths of the w01 source).
var w01Mouths = [][2]float64{{10, 39.6}, {30.9, 48}, {48, 34.5}, {30.4, 12.7}}

// w01ServiceNPCs are the camp NPC stands with a service (npc/npcs
// service_ids not empty).
var w01ServiceNPCs = []string{"npc_qh_01_stand", "npc_qh_02_stand", "npc_qh_03_stand", "npc_qh_05_stand",
	"npc_qh_06_stand", "npc_qh_07_stand"}

type box struct{ x0, y0, x1, y1 float64 }

func metres(v int64) float64 { return float64(v) / 1000 }

func mpt(p Pt) [2]float64 { return [2]float64{metres(p.X), metres(p.Y)} }

func propBox(p Prop) box {
	s := w01PropArt[p.ArtID]
	e, n := s.e, s.n
	if p.Mirror {
		e, n = n, e
	}
	x, y := metres(p.At.X), metres(p.At.Y)
	return box{x - e/2, y - n/2, x + e/2, y + n/2}
}

func (b box) dist(p [2]float64) float64 {
	dx := math.Max(math.Max(b.x0-p[0], 0), p[0]-b.x1)
	dy := math.Max(math.Max(b.y0-p[1], 0), p[1]-b.y1)
	return math.Hypot(dx, dy)
}

func (b box) overlaps(o box) bool { return b.x0 < o.x1 && o.x0 < b.x1 && b.y0 < o.y1 && o.y0 < b.y1 }

func (b box) corners() [4][2]float64 {
	return [4][2]float64{{b.x0, b.y0}, {b.x1, b.y0}, {b.x1, b.y1}, {b.x0, b.y1}}
}

func segPointDist(a, b, p [2]float64) float64 {
	vx, vy := b[0]-a[0], b[1]-a[1]
	l2 := vx*vx + vy*vy
	t := 0.0
	if l2 > 0 {
		t = math.Max(0, math.Min(1, ((p[0]-a[0])*vx+(p[1]-a[1])*vy)/l2))
	}
	return math.Hypot(a[0]+t*vx-p[0], a[1]+t*vy-p[1])
}

func segsCross(a, b, c, d [2]float64) bool {
	o := func(p, q, r [2]float64) float64 { return (q[0]-p[0])*(r[1]-p[1]) - (q[1]-p[1])*(r[0]-p[0]) }
	return o(a, b, c)*o(a, b, d) < 0 && o(c, d, a)*o(c, d, b) < 0
}

// segDist is the distance between a segment and the box (0 when they meet).
func (b box) segDist(a, c [2]float64) float64 {
	if b.dist(a) == 0 || b.dist(c) == 0 {
		return 0
	}
	cs := b.corners()
	d := math.Min(b.dist(a), b.dist(c))
	for i := range cs {
		if segsCross(a, c, cs[i], cs[(i+1)%4]) {
			return 0
		}
		d = math.Min(d, segPointDist(a, c, cs[i]))
	}
	return d
}

func inPolygon(poly [][2]float64, p [2]float64) bool {
	in := false
	for i := range poly {
		a, b := poly[i], poly[(i+1)%len(poly)]
		if (a[1] > p[1]) != (b[1] > p[1]) && p[0] < a[0]+(p[1]-a[1])*(b[0]-a[0])/(b[1]-a[1]) {
			in = !in
		}
	}
	return in
}

func (b box) hitsPolygon(poly []Pt) bool {
	pm := make([][2]float64, len(poly))
	for i, p := range poly {
		pm[i] = mpt(p)
		if b.dist(pm[i]) == 0 {
			return true
		}
	}
	for _, c := range b.corners() {
		if inPolygon(pm, c) {
			return true
		}
	}
	for i := range pm {
		if b.segDist(pm[i], pm[(i+1)%len(pm)]) == 0 {
			return true
		}
	}
	return false
}

func onRoad(m *Map, b box) bool {
	for _, a := range m.Ground.Areas {
		if b.hitsPolygon(a.Polygon) {
			return true
		}
	}
	for _, p := range m.Ground.Paths {
		for i := 0; i+1 < len(p.Points); i++ {
			if b.segDist(mpt(p.Points[i]), mpt(p.Points[i+1])) < metres(p.Width)/2 {
				return true
			}
		}
	}
	return false
}

func markerByID(m *Map) map[string]Marker {
	out := map[string]Marker{}
	for _, mk := range m.Markers {
		out[mk.ID] = mk
	}
	return out
}

func facingOf(t *testing.T, mk Marker) float64 {
	t.Helper()
	if mk.FacingDeg == nil {
		t.Fatalf("%s has no facing_deg", mk.ID)
	}
	return float64(*mk.FacingDeg) * math.Pi / 180
}

// clearSquare is the 6 × 6 m square in front of a service entry: in front
// of an NPC along its facing, south of a service shed (the open front of
// the shed art faces the camera).
func clearSquare(at [2]float64, facing float64) box {
	cx, cy := at[0]+clearM/2*math.Cos(facing), at[1]+clearM/2*math.Sin(facing)
	return box{cx - clearM/2, cy - clearM/2, cx + clearM/2, cy + clearM/2}
}

func w01ClearSquares(t *testing.T, m *Map) map[string]box {
	byID := markerByID(m)
	out := map[string]box{}
	for _, id := range w01ServiceNPCs {
		mk := byID[id]
		out[id] = clearSquare(mpt(mk.Circle.C), facingOf(t, mk))
	}
	for _, p := range m.Props {
		if p.ArtID == artShed {
			b := propBox(p)
			cx := (b.x0 + b.x1) / 2
			out[p.ID] = box{cx - clearM/2, b.y0 - clearM, cx + clearM/2, b.y0}
		}
	}
	return out
}

func TestW01PropsArtAndPlacement(t *testing.T) {
	m := w01Map(t)
	if len(m.Props) == 0 {
		t.Fatal("w01 has no props")
	}
	for _, p := range m.Props {
		base, _, _ := strings.Cut(p.ID, "#")
		if !strings.HasPrefix(base, "qh_") {
			t.Errorf("prop %s: ids start with qh_", p.ID)
		}
		spec, ok := w01PropArt[p.ArtID]
		if !ok {
			t.Errorf("prop %s: art %s is not a delivered w01 piece", p.ID, p.ArtID)
			continue
		}
		b := propBox(p)
		if b.x0 < 0 || b.y0 < 0 || b.x1 > metres(m.Size.X) || b.y1 > metres(m.Size.Y) {
			t.Errorf("prop %s off the map", p.ID)
		}
		if !spec.gate && p.ArtID != artRespawnSeal && onRoad(m, b) {
			t.Errorf("prop %s %v lies on a road", p.ID, b)
		}
		for _, c := range m.SpawnCircles {
			// ISS-371c: a band circle is drawn only; props keep off its points.
			if !c.Band && b.dist(mpt(c.Circle.C)) < metres(c.Circle.R) {
				t.Errorf("prop %s lies in spawn circle %s", p.ID, c.ID)
			}
		}
	}
}

func TestW01CampPiecesKeepClear(t *testing.T) {
	m := w01Map(t)
	var stands [][2]float64
	var names []string
	for _, mk := range m.Markers {
		if mk.Type == "NPC" {
			stands, names = append(stands, mpt(mk.Circle.C)), append(names, mk.ID)
		}
	}
	birth, respawn := mpt(m.SpawnPoints[0].Circle.C), mpt(m.RespawnPoints[0].Circle.C)
	squares := w01ClearSquares(t, m)
	for _, p := range m.Props {
		spec := w01PropArt[p.ArtID]
		b := propBox(p)
		if spec.camp {
			for i, s := range stands {
				if d := b.dist(s); d < keepM {
					t.Errorf("camp piece %s is %.2f m from %s", p.ID, d, names[i])
				}
			}
			if d := b.dist(birth); d < keepM {
				t.Errorf("camp piece %s is %.2f m from the birth point", p.ID, d)
			}
			if d := b.dist(respawn); p.ArtID != artRespawnSeal && d < keepM {
				t.Errorf("camp piece %s is %.2f m from the respawn point", p.ID, d)
			}
			for _, mo := range w01Mouths {
				if d := b.dist(mo); d < keepM {
					t.Errorf("camp piece %s is %.2f m from road mouth %v", p.ID, d, mo)
				}
			}
		}
		// The respawn seal is a flat walkable plate fixed on the respawn
		// point (BATCH 第 4 组); nothing else enters a clear square.
		for id, sq := range squares {
			if id != p.ID && p.ArtID != artRespawnSeal && b.overlaps(sq) {
				t.Errorf("prop %s stands in the clear square in front of %s", p.ID, id)
			}
		}
	}
}

// Screen-down is south-west (world-projection.md §2: the camera looks from
// the south-west, screen bottom is south-west): no tall prop within 3 m on
// that side of an NPC stand, so nothing stands between the NPC and the
// camera.
func TestW01NoTallPropScreenDownOfNPCs(t *testing.T) {
	m := w01Map(t)
	for _, mk := range m.Markers {
		if mk.Type != "NPC" {
			continue
		}
		s := mpt(mk.Circle.C)
		for _, p := range m.Props {
			if w01PropArt[p.ArtID].low {
				continue
			}
			b := propBox(p)
			if b.dist(s) >= keepM {
				continue
			}
			for _, c := range b.corners() {
				if -(c[0]-s[0])-(c[1]-s[1]) > 0 {
					t.Errorf("tall prop %s within 3 m screen-down of %s", p.ID, mk.ID)
					break
				}
			}
		}
	}
}

// The controller's 2026-12-17 facings: NPCs face the camera side.
func TestW01NPCFacings(t *testing.T) {
	want := map[string]int64{"npc_qh_01_stand": 270, "npc_qh_02_stand": 270, "npc_qh_04_stand": 270,
		"npc_qh_05_stand": 270, "npc_qh_06_stand": 270, "npc_wl_02_stand": 270,
		"npc_qh_03_stand": 180, "npc_qh_07_stand": 180, "npc_qm_02_stand": 225}
	byID := markerByID(w01Map(t))
	for id, f := range want {
		mk, ok := byID[id]
		if !ok || mk.FacingDeg == nil {
			t.Errorf("%s has no facing, want %d", id, f)
		} else if *mk.FacingDeg != f {
			t.Errorf("%s facing %d, want %d", id, *mk.FacingDeg, f)
		}
	}
}

func TestW01DecorationAnchors(t *testing.T) {
	m := w01Map(t)
	if len(m.Blockers) != 5+len(w01CampFillIDs) || m.NavmeshVersion != 3 {
		t.Errorf("%d source blockers navmesh %d: 5 cliffs plus the P2-D18 camp fillers, navmesh 3 (prop blockers)", len(m.Blockers), m.NavmeshVersion)
	}
	byID := markerByID(m)
	for id, art := range map[string]string{
		"lm_qh_duanwei":   "ENV_LMQHDUANWEI_DEFAULT_LANDMARK_V001",
		"lm_qh_huohuolin": "ENV_LMQHHUOHUOLIN_DEFAULT_LANDMARK_V002",
		"lm_qh_liexi":     "ENV_LMQHLIEXI_DEFAULT_LANDMARK_V001",
	} {
		if byID[id].ArtID != art {
			t.Errorf("%s art %q, want %s", id, byID[id].ArtID, art)
		}
	}
	at := func(art string, x, y float64) int {
		n := 0
		for _, p := range m.Props {
			if p.ArtID == art && mpt(p.At) == [2]float64{x, y} {
				n++
			}
		}
		return n
	}
	for _, c := range []struct {
		art  string
		x, y float64
	}{
		{"ENV_GATEQHCITY_DEFAULT_LANDMARK_V001", 14, 38},
		{"ENV_GATEQHBS_DEFAULT_LANDMARK_V001", 202, 54},
		{artRespawnSeal, 31, 27},
	} {
		if at(c.art, c.x, c.y) != 1 {
			t.Errorf("no single %s at (%v, %v)", c.art, c.x, c.y)
		}
	}
	// The camp transit stone in front of 程鹤 is the waystone marker
	// lm_qh_waystone since P2-D05, no longer a prop.
	transit := 0
	for _, p := range m.Props {
		if p.ArtID == "ENV_FIELD_CAMPTRANSIT_LANDMARK_V001" {
			transit++
		}
	}
	for _, mk := range m.Markers {
		if mk.ArtID == "ENV_FIELD_CAMPTRANSIT_LANDMARK_V001" && mk.Enabled && mpt(mk.Circle.C) == [2]float64{25.7, 38} {
			transit++
		}
	}
	if transit != 1 {
		t.Errorf("%d camp waystones, want 1 (in front of 程鹤)", transit)
	}
}
