package mapbake

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// DEC-173 (D line, 2026-12-17): decorative props live in a top-level props
// list (data/maps/README.md "摆件 props"): a single piece at (x_m, y_m) or a
// run of pieces along a polyline. The bake expands both into a flat props
// array; props never block and never reach the navmesh.

const (
	artFence  = "ENV_W01CAMP_FENCESTRAIGHT_LANDMARK_V001"
	artCorner = "ENV_W01CAMP_FENCECORNER_LANDMARK_V001"
	artTent   = "ENV_W01CAMP_TENTA_LANDMARK_V001"
)

func withProps(lines ...string) string {
	return baseMap + "props:\n" + strings.Join(lines, "\n") + "\n"
}

type bakedProp struct {
	ID     string `json:"id"`
	ArtID  string `json:"art_id"`
	X      int64  `json:"x_mm"`
	Y      int64  `json:"y_mm"`
	Mirror bool   `json:"mirror"`
}

func bakeProps(t *testing.T, src string) ([]bakedProp, map[string]json.RawMessage) {
	t.Helper()
	res, err := Bake([]byte(src), Rules{})
	if err != nil {
		t.Fatal(err)
	}
	var tree map[string]json.RawMessage
	if err := json.Unmarshal(res.Bake, &tree); err != nil {
		t.Fatal(err)
	}
	var props []bakedProp
	if raw, ok := tree["props"]; ok {
		if err := json.Unmarshal(raw, &props); err != nil {
			t.Fatal(err)
		}
	}
	return props, tree
}

func TestPropsParseRejectsBadForms(t *testing.T) {
	cases := map[string]string{
		"both forms":        "  - {id: p1, art_id: " + artTent + ", x_m: 5, y_m: 5, along: [[1, 1], [9, 1]], spacing_m: 4}",
		"neither form":      "  - {id: p1, art_id: " + artTent + "}",
		"one point":         "  - {id: p1, art_id: " + artFence + ", along: [[1, 1]], spacing_m: 4}",
		"zero spacing":      "  - {id: p1, art_id: " + artFence + ", along: [[1, 1], [9, 1]], spacing_m: 0}",
		"negative spacing":  "  - {id: p1, art_id: " + artFence + ", along: [[1, 1], [9, 1]], spacing_m: -2}",
		"run no spacing":    "  - {id: p1, art_id: " + artFence + ", along: [[1, 1], [9, 1]]}",
		"no art":            "  - {id: p1, x_m: 5, y_m: 5}",
		"corner on single":  "  - {id: p1, art_id: " + artTent + ", x_m: 5, y_m: 5, corner_art_id: " + artCorner + "}",
		"mirror on run":     "  - {id: p1, art_id: " + artFence + ", along: [[1, 1], [9, 1]], spacing_m: 4, mirror: true}",
		"run with no piece": "  - {id: p1, art_id: " + artFence + ", along: [[1, 1], [3, 1]], spacing_m: 4}",
	}
	for name, line := range cases {
		if _, err := Parse([]byte(withProps(line))); err == nil {
			t.Errorf("%s: parse accepted %s", name, line)
		}
	}
}

func TestPropRunExpansion(t *testing.T) {
	src := withProps(
		"  - {id: fence, art_id: "+artFence+", along: [[10, 50], [22, 50], [22, 58]], spacing_m: 4, corner_art_id: "+artCorner+"}",
		"  - {id: tent, art_id: "+artTent+", x_m: 5.5, y_m: 50}",
		"  - {id: tent_m, art_id: "+artTent+", x_m: 15, y_m: 56.25, mirror: true}",
	)
	got, _ := bakeProps(t, src)
	// Length 12 + 8 = 20 m: five pieces at 2, 6, 10, 14, 18 m; the corner
	// sits at the interior vertex (12 m) and is numbered in arc order.
	want := []bakedProp{
		{"fence#1", artFence, 12000, 50000, false},
		{"fence#2", artFence, 16000, 50000, false},
		{"fence#3", artFence, 20000, 50000, false},
		{"fence#4", artCorner, 22000, 50000, false},
		{"fence#5", artFence, 22000, 52000, true},
		{"fence#6", artFence, 22000, 56000, true},
		{"tent", artTent, 5500, 50000, false},
		{"tent_m", artTent, 15000, 56250, true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("props\n got %+v\nwant %+v", got, want)
	}
}

// Runs on diagonal segments pick the mirror by the larger axis; the pieces
// are spread by arc length and rounded to whole millimetres.
func TestPropRunDiagonalMirror(t *testing.T) {
	got, _ := bakeProps(t, withProps("  - {id: grass, art_id: "+artTent+", along: [[10, 50], [13, 54]], spacing_m: 2.5}"))
	want := []bakedProp{
		{"grass#1", artTent, 10750, 51000, true},
		{"grass#2", artTent, 12250, 53000, true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("props\n got %+v\nwant %+v", got, want)
	}
}

func TestPropsSortedRegardlessOfSourceOrder(t *testing.T) {
	a := "  - {id: b_tent, art_id: " + artTent + ", x_m: 5.5, y_m: 50}"
	b := "  - {id: a_run, art_id: " + artFence + ", along: [[10, 50], [54, 50]], spacing_m: 4}"
	p1, _ := bakeProps(t, withProps(a, b))
	p2, _ := bakeProps(t, withProps(b, a))
	if !reflect.DeepEqual(p1, p2) {
		t.Fatalf("order depends on source order:\n%+v\n%+v", p1, p2)
	}
	// Natural order of the piece number: a_run#2 before a_run#10.
	if len(p1) != 12 || p1[1].ID != "a_run#2" || p1[9].ID != "a_run#10" || p1[11].ID != "b_tent" {
		t.Errorf("order %+v", p1)
	}
}

// Props never block: the grid, blockers and probes are the same with and
// without them, even for a prop standing in the open; a map without props
// has no props key (existing hashes stay).
func TestPropsNeverBlock(t *testing.T) {
	_, plain := bakeProps(t, baseMap)
	if _, ok := plain["props"]; ok {
		t.Fatal("map without props has a props key")
	}
	src := withProps(
		"  - {id: tent, art_id: "+artTent+", x_m: 25, y_m: 30}",
		"  - {id: fence, art_id: "+artFence+", along: [[14, 30], [14, 50]], spacing_m: 4}",
	)
	props, tree := bakeProps(t, src)
	if len(props) != 6 {
		t.Fatalf("%d props, want 6", len(props))
	}
	for _, key := range []string{"grid", "blockers", "markers", "routes"} {
		if string(tree[key]) != string(plain[key]) {
			t.Errorf("%s changed by props", key)
		}
	}
	m := mustParse(t, src)
	if is := Check(m, onRules); len(is) != 0 {
		t.Errorf("props raise issues: %v", is)
	}
	base, withP := mustParse(t, baseMap), m
	withP.SourceHash = base.SourceHash // the source differs; the probe results must not
	if string(Probes(base)) != string(Probes(withP)) {
		t.Error("probes changed by props")
	}
}
