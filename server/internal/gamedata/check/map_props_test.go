package check

import (
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapsrc"
)

// Props (data/maps/README.md "摆件 props"): the schema takes a single piece
// or a run, not both or neither; a run needs two points and a positive
// spacing; a prop id shares the map's object-ID space. Every art_id and
// corner_art_id must be in the asset manifest.

const (
	fxPropArt    = "ENV_FXTENT_DEFAULT_LANDMARK_V001"
	fxPropFence  = "ENV_FXFENCE_DEFAULT_LANDMARK_V001"
	fxPropCorner = "ENV_FXCORNER_DEFAULT_LANDMARK_V001"
)

func withPropLines(lines ...string) func(string) string {
	return func(s string) string {
		i := strings.Index(s, "# 手选探针线段")
		return s[:i] + "props:\n" + strings.Join(lines, "\n") + "\n" + s[i:]
	}
}

func propIssues(set *mapsrc.Set) []string {
	var out []string
	for _, is := range set.Issues {
		if s := is.String(); strings.Contains(s, "fx_square") && strings.Contains(s, "/props") {
			out = append(out, s)
		}
	}
	return out
}

func goodPropSet(t *testing.T) *mapsrc.Set {
	return mapSet(t, withPropLines(
		"  - {id: fx_tent, art_id: "+fxPropArt+", x_m: 15, y_m: 4, mirror: true}",
		"  - {id: fx_fence, art_id: "+fxPropFence+", along: [[1, 1], [9, 1], [9, 5]], spacing_m: 4, corner_art_id: "+fxPropCorner+"}",
	))
}

func TestMapPropsSchema(t *testing.T) {
	for _, is := range goodPropSet(t).Issues {
		if strings.Contains(is.String(), "fx_square") {
			t.Fatalf("good props rejected: %s", is)
		}
	}
	for name, line := range map[string]string{
		"both":        "  - {id: fx_p, art_id: " + fxPropArt + ", x_m: 5, y_m: 5, along: [[1, 1], [9, 1]], spacing_m: 4}",
		"neither":     "  - {id: fx_p, art_id: " + fxPropArt + "}",
		"one point":   "  - {id: fx_p, art_id: " + fxPropArt + ", along: [[1, 1]], spacing_m: 4}",
		"zero space":  "  - {id: fx_p, art_id: " + fxPropArt + ", along: [[1, 1], [9, 1]], spacing_m: 0}",
		"no spacing":  "  - {id: fx_p, art_id: " + fxPropArt + ", along: [[1, 1], [9, 1]]}",
		"no art":      "  - {id: fx_p, x_m: 5, y_m: 5}",
		"bad art":     "  - {id: fx_p, art_id: tent, x_m: 5, y_m: 5}",
		"run mirror":  "  - {id: fx_p, art_id: " + fxPropArt + ", along: [[1, 1], [9, 1]], spacing_m: 4, mirror: true}",
		"lone corner": "  - {id: fx_p, art_id: " + fxPropArt + ", x_m: 5, y_m: 5, corner_art_id: " + fxPropCorner + "}",
		"same id":     "  - {id: elite_e, art_id: " + fxPropArt + ", x_m: 5, y_m: 5}",
	} {
		if is := propIssues(mapSet(t, withPropLines(line))); len(is) == 0 {
			t.Errorf("%s: accepted %s", name, line)
		}
	}
}

func TestMapPropArtIDsInManifest(t *testing.T) {
	set := goodPropSet(t)
	run := func(resources map[string]bool) []Finding {
		f := mapFixture(t)
		ctx := f.context()
		ctx.Maps = set
		ctx.Text = &TextCatalog{Keys: map[string]bool{}, Resources: resources}
		c, _ := Default().Get(ExtraMapRefs)
		return c.Run(ctx)
	}
	all := run(map[string]bool{})
	mustFail(t, all, ExtraMapRefs, "art_id", fxPropArt, "fx_tent")
	mustFail(t, all, ExtraMapRefs, "art_id", fxPropFence, "fx_fence")
	mustFail(t, all, ExtraMapRefs, "corner_art_id", fxPropCorner, "fx_fence")
	for _, fd := range run(map[string]bool{fxPropArt: true, fxPropFence: true, fxPropCorner: true}) {
		if strings.Contains(fd.String(), "art_id") {
			t.Errorf("resources present but finding: %s", fd)
		}
	}
}
