package mapbake

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// P2-D18 (controller ruling 2026-12-17): some props are solid. The footprint
// table data/maps/prop_footprints.yaml (README §2.7), keyed by art_id, turns
// every prop whose art it lists, and every enabled marker carrying such an
// art_id, into a blocker prop:<id> (rect, strip for run pieces, corner L for
// run corners). The bake folds them into the edge table and the grid.

const (
	artShedT   = "ENV_W01CAMP_SERVICESHED_LANDMARK_V001"
	artForgeT  = "ENV_TOWN01_FORGE_LANDMARK_V001"
	artPineT   = "ENV_W01SET_PINEA_LANDMARK_V001"
	fixtureFPs = `format_version: 1
footprints:
  - {art_id: ` + artTent + `, shape: rect, size_m: [6, 4]}
  - {art_id: ` + artForgeT + `, shape: rect, size_m: [7, 5], offset_m: [-3.5, 1]}
  - {art_id: ` + artFence + `, shape: strip, thickness_m: 0.4}
  - {art_id: ` + artCorner + `, shape: corner, arm_m: 1, thickness_m: 0.4}
`
)

func fixtureFootprints(t *testing.T) Footprints {
	t.Helper()
	fp, err := ParseFootprints([]byte(fixtureFPs))
	if err != nil {
		t.Fatal(err)
	}
	return fp
}

// propBlockersOf parses src and applies the fixture footprints, returning
// the prop-derived blockers by id.
func propBlockersOf(t *testing.T, src string) map[string][]Pt {
	t.Helper()
	m := mustParse(t, src)
	n := len(m.Blockers)
	if err := addPropBlockers(m, fixtureFootprints(t)); err != nil {
		t.Fatal(err)
	}
	out := map[string][]Pt{}
	for _, b := range m.Blockers[n:] {
		out[b.ID] = b.Polygon
	}
	return out
}

func rectPoly(x0, y0, x1, y1 int64) []Pt {
	return []Pt{pt(x0, y0), pt(x1, y0), pt(x1, y1), pt(x0, y1)}
}

func TestParseFootprintsRejectsBadForms(t *testing.T) {
	for name, src := range map[string]string{
		"not a mapping":      "- 1\n",
		"wrong format":       "format_version: 2\nfootprints: []\n",
		"unknown shape":      "format_version: 1\nfootprints:\n  - {art_id: A_B, shape: circle, size_m: [1, 1]}\n",
		"rect without size":  "format_version: 1\nfootprints:\n  - {art_id: A_B, shape: rect}\n",
		"rect zero size":     "format_version: 1\nfootprints:\n  - {art_id: A_B, shape: rect, size_m: [0, 1]}\n",
		"strip without t":    "format_version: 1\nfootprints:\n  - {art_id: A_B, shape: strip}\n",
		"corner without arm": "format_version: 1\nfootprints:\n  - {art_id: A_B, shape: corner, thickness_m: 0.4}\n",
		"duplicate art":      "format_version: 1\nfootprints:\n  - {art_id: A_B, shape: rect, size_m: [1, 1]}\n  - {art_id: A_B, shape: rect, size_m: [2, 2]}\n",
		"missing art":        "format_version: 1\nfootprints:\n  - {shape: rect, size_m: [1, 1]}\n",
		"stray key":          "format_version: 1\nfootprints:\n  - {art_id: A_B, shape: strip, thickness_m: 0.4, size_m: [1, 1]}\n",
	} {
		if _, err := ParseFootprints([]byte(src)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// A rect piece blocks its footprint around the anchor; an offset moves the
// footprint centre; mirror swaps east and north, the offset included.
func TestPropRectBlockers(t *testing.T) {
	got := propBlockersOf(t, withProps(
		"  - {id: tent, art_id: "+artTent+", x_m: 25, y_m: 30}",
		"  - {id: tent_m, art_id: "+artTent+", x_m: 25, y_m: 45, mirror: true}",
		"  - {id: forge, art_id: "+artForgeT+", x_m: 50, y_m: 30}",
		"  - {id: forge_m, art_id: "+artForgeT+", x_m: 50, y_m: 45, mirror: true}",
		"  - {id: pine, art_id: "+artPineT+", x_m: 15, y_m: 50}",
	))
	want := map[string][]Pt{
		"prop:tent":    rectPoly(22000, 28000, 28000, 32000),
		"prop:tent_m":  rectPoly(23000, 42000, 27000, 48000),
		"prop:forge":   rectPoly(43000, 28500, 50000, 33500), // centre (46.5, 31)
		"prop:forge_m": rectPoly(48500, 38000, 53500, 45000), // offset (1, -3.5), 5 × 7
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rect blockers\n got %v\nwant %v", got, want)
	}
}

// A run of strip pieces gives one thin strip per piece along its segment,
// spacing long; a corner piece gives an L along the two segments it joins.
func TestPropRunStripsAndCorner(t *testing.T) {
	got := propBlockersOf(t, withProps(
		"  - {id: fence, art_id: "+artFence+", along: [[14, 30], [14, 38], [22, 38]], spacing_m: 4, corner_art_id: "+artCorner+"}",
	))
	want := map[string][]Pt{
		"prop:fence#1": rectPoly(13800, 30000, 14200, 34000),
		"prop:fence#2": rectPoly(13800, 34000, 14200, 38000),
		// corner at (14, 38): arms towards (14, 30) (south) and (22, 38) (east)
		"prop:fence#3": {pt(13800, 38200), pt(13800, 37000), pt(14200, 37000), pt(14200, 37800), pt(15000, 37800), pt(15000, 38200)},
		"prop:fence#4": rectPoly(14000, 37800, 18000, 38200),
		"prop:fence#5": rectPoly(18000, 37800, 22000, 38200),
	}
	if len(got) != len(want) {
		t.Fatalf("%d run blockers, want %d: %v", len(got), len(want), got)
	}
	for id, w := range want {
		if !samePolygon(got[id], w) {
			t.Errorf("%s: %v, want %v", id, got[id], w)
		}
	}
}

// samePolygon compares two polygons as vertex cycles in either direction.
func samePolygon(a, b []Pt) bool {
	if len(a) != len(b) {
		return false
	}
	n := len(a)
	for s := 0; s < n; s++ {
		fw, bw := true, true
		for i := 0; i < n; i++ {
			if a[i] != b[(s+i)%n] {
				fw = false
			}
			if a[i] != b[((s-i)%n+n)%n] {
				bw = false
			}
		}
		if fw || bw {
			return true
		}
	}
	return false
}

// Strips and corners only fit runs; a strip on a slanted segment or a
// corner that is not a right angle between axis-aligned segments is a bake
// error, not a silent leak.
func TestPropBlockerShapeErrors(t *testing.T) {
	fp := fixtureFootprints(t)
	for name, line := range map[string]string{
		"single strip":    "  - {id: f, art_id: " + artFence + ", x_m: 20, y_m: 30}",
		"single corner":   "  - {id: f, art_id: " + artCorner + ", x_m: 20, y_m: 30}",
		"slanted strip":   "  - {id: f, art_id: " + artFence + ", along: [[14, 30], [22, 36]], spacing_m: 4}",
		"slanted corner":  "  - {id: f, art_id: " + artFence + ", along: [[14, 30], [14, 38], [20, 44]], spacing_m: 4, corner_art_id: " + artCorner + "}",
		"rect on a run":   "  - {id: f, art_id: " + artTent + ", along: [[14, 30], [14, 38]], spacing_m: 4}",
		"outside the map": "  - {id: f, art_id: " + artTent + ", x_m: 58, y_m: 30}",
	} {
		m := mustParse(t, withProps(line))
		err := addPropBlockers(m, fp)
		if name == "rect on a run" {
			if err != nil {
				t.Errorf("%s: %v (a rect piece in a run blocks its rect)", name, err)
			}
			continue
		}
		if name == "outside the map" {
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if is := Check(m, Rules{}); !hasIssue(is, CheckGeometry, "prop:f") {
				t.Errorf("%s: no geometry issue for prop:f: %v", name, is)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), "f") {
			t.Errorf("%s: err %v", name, err)
		}
	}
}

// Enabled markers with a listed art_id block like props (town01 function
// buildings); disabled ones and unlisted art do not.
func TestMarkerFootprintBlockers(t *testing.T) {
	src := edit(t, withProps("  - {id: pine, art_id: "+artPineT+", x_m: 15, y_m: 50}"),
		"markers:\n", "markers:\n"+
			"  - {id: lm_forge, marker_type: LANDMARK, x_m: 50, y_m: 30, radius_m: 1.5, art_id: "+artForgeT+"}\n"+
			"  - {id: lm_off, marker_type: LANDMARK, x_m: 50, y_m: 45, radius_m: 1.5, enabled: false, art_id: "+artForgeT+"}\n"+
			"  - {id: lm_pine, marker_type: LANDMARK, x_m: 25, y_m: 50, radius_m: 1.5, art_id: "+artPineT+"}\n")
	got := propBlockersOf(t, src)
	want := map[string][]Pt{"prop:lm_forge": rectPoly(43000, 28500, 50000, 33500)}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("marker blockers %v, want %v", got, want)
	}
}

// The bake product lists the source blockers first, then the prop blockers
// sorted by id; the grid cells under them are blocked; with no footprint
// table nothing blocks (fixtures and sample maps).
func TestBakeFoldsPropBlockers(t *testing.T) {
	src := withProps(
		"  - {id: tent_b, art_id: "+artTent+", x_m: 25, y_m: 30}",
		"  - {id: tent_a, art_id: "+artTent+", x_m: 25, y_m: 45}",
	)
	res, err := Bake([]byte(src), Rules{Footprints: fixtureFootprints(t)})
	if err != nil {
		t.Fatal(err)
	}
	var b baked
	if err := json.Unmarshal(res.Bake, &b); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, x := range b.Blockers {
		ids = append(ids, x.ID)
	}
	if want := []string{"blk_wall", "prop:tent_a", "prop:tent_b"}; !reflect.DeepEqual(ids, want) {
		t.Errorf("blockers %v, want %v", ids, want)
	}
	if c := b.Grid.Walkable[30000/cellMM][25000/cellMM]; c != blockedCell {
		t.Errorf("grid under the tent is %q", c)
	}
	plain, err := Bake([]byte(src), Rules{})
	if err != nil {
		t.Fatal(err)
	}
	var p baked
	if err := json.Unmarshal(plain.Bake, &p); err != nil {
		t.Fatal(err)
	}
	if len(p.Blockers) != 1 {
		t.Errorf("without a footprint table %d blockers, want 1", len(p.Blockers))
	}
}
