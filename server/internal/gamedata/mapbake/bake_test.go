package mapbake

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
)

// P1-D02: the sample map of P1-S05 bakes to its expected files byte for byte.

var (
	sampleDir  = filepath.Join("..", "..", "..", "..", "data", "maps", "test_s05_square")
	repoConfig = filepath.Join("..", "..", "..", "..", "data", "config")
	repoSchema = filepath.Join("..", "..", "..", "..", "data", "schema")
)

func readFile(t testing.TB, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestSampleBakesToExpected(t *testing.T) {
	src := readFile(t, filepath.Join(sampleDir, "map.yaml"))
	res, err := Bake(src, Rules{})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(res.Map.ProbeSegments); n != 7 {
		t.Fatalf("sample probe segments: %d, want 7", n)
	}
	for _, c := range []struct {
		name string
		got  []byte
	}{{"expected.bake.json", res.Bake}, {"expected.probes.json", res.Probes}} {
		want := readFile(t, filepath.Join(sampleDir, c.name))
		if !bytes.Equal(c.got, want) {
			t.Errorf("%s differs at byte %d (got %d bytes, want %d)", c.name, firstDiff(c.got, want), len(c.got), len(want))
		}
	}
	again, err := Bake(src, Rules{})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(res.Bake, again.Bake) || !bytes.Equal(res.Probes, again.Probes) || !bytes.Equal(res.Debug, again.Debug) {
		t.Error("two bakes of the same source differ")
	}
	if !bytes.HasPrefix(res.Debug, []byte("<svg")) {
		t.Error("debug picture is not an SVG")
	}
}

func firstDiff(a, b []byte) int {
	for i := range a {
		if i >= len(b) || a[i] != b[i] {
			return i
		}
	}
	return len(a)
}

func TestSampleFailsWithDistanceRules(t *testing.T) {
	// The sample is 20 m wide: the formal distance rules cannot hold on it,
	// which is why they are switched off for test_ maps.
	m := mustParse(t, string(readFile(t, filepath.Join(sampleDir, "map.yaml"))))
	is := Check(m, formalRules(t))
	if !hasIssue(is, CheckSpawnSafe, "pool_a") || !hasIssue(is, CheckBlockerLoop, "blk_wall") {
		t.Fatalf("distance rules on the sample: %v", is)
	}
}

func formalRules(t testing.TB) Rules {
	t.Helper()
	snap := repoSnapshot(t)
	ps, ok := snap.ParamSet(RulesParamSet)
	if !ok {
		t.Fatalf("parameter set %s missing", RulesParamSet)
	}
	class, ok := snap.ParamSet(ClassParamSet)
	if !ok {
		t.Fatalf("parameter set %s missing", ClassParamSet)
	}
	r, err := RulesFromParams(ps, class)
	if err != nil {
		t.Fatal(err)
	}
	r.Footprints = repoFootprints(t)
	if !r.Distance || r.SpawnSafeGapMM <= 0 || r.BlockerLoopGapMM <= 0 || r.CampToPoolWalkMS <= 0 ||
		r.PoolToExtractWalkMS <= 0 || r.WalkSpeedMMPerS <= 0 || r.TutorialSpawnSafeGapMM <= 0 {
		t.Fatalf("rules %+v", r)
	}
	return r
}

func TestRulesFromParamsRejectsMissing(t *testing.T) {
	empty := func(id string) gamedata.ParamSet {
		return gamedata.ParamSet{ID: id, Params: map[string]gamedata.Param{}}
	}
	if _, err := RulesFromParams(empty(RulesParamSet), empty(ClassParamSet)); err == nil {
		t.Fatal("missing parameters accepted")
	}
	full := gamedata.ParamSet{ID: RulesParamSet, Params: map[string]gamedata.Param{
		paramSpawnSafeGap: {Type: "_m", Value: int64(18)}, paramBlockerLoopGM: {Type: "_m", Value: int64(4)},
		paramTutorialSafeGap: {Type: "_m", Value: int64(3)},
		paramGateSpawnGap:    {Type: "_m", Value: int64(8)}, paramEliteSafeGap: {Type: "_m", Value: int64(35)},
		paramEliteSpacing: {Type: "_m", Value: int64(60)}, paramNPCSpacing: {Type: "_m", Value: int64(4)},
		paramCampToPoolMS: {Type: "_ms", Value: int64(1)}, paramPoolToExtract: {Type: "_ms", Value: int64(1)}}}
	if _, err := RulesFromParams(full, empty(ClassParamSet)); err == nil || !strings.Contains(err.Error(), paramWalkSpeedMMPS) {
		t.Fatalf("missing walking speed: %v", err)
	}
}

func TestCameraZoom(t *testing.T) {
	cases := []struct {
		name, from, to string
		want           string // substring of the product, or "" for an issue
		issueObj       string
	}{
		{"default 1", "", "", `"camera_zoom":1,`, ""},
		{"written", "size_m: {x_m: 60, y_m: 60}", "size_m: {x_m: 60, y_m: 60}\ncamera_zoom: 0.8", `"camera_zoom":0.8,`, ""},
		{"below 0.6", "size_m: {x_m: 60, y_m: 60}", "size_m: {x_m: 60, y_m: 60}\ncamera_zoom: 0.55", "", ""},
		{"zone zoom below 0.6", "zoom: 0.75", "zoom: 0.5", "", "cz_arena"},
		{"circle zone outside", "circle: {x_m: 50, y_m: 50, radius_m: 4}", "circle: {x_m: 50, y_m: 58, radius_m: 4}", "", "cz_arena"},
		{"polygon zone outside", "[[44, 0], [60, 0], [60, 8], [44, 8]]", "[[44, 0], [61, 0], [60, 8], [44, 8]]", "", "cz_east"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := mustParse(t, edit(t, baseMap, c.from, c.to))
			is := Check(m, Rules{})
			if c.want != "" {
				if len(is) != 0 {
					t.Fatalf("issues: %v", is)
				}
				if p := string(Product(m)); !strings.Contains(p, c.want) {
					t.Fatalf("product lacks %s: %.200s", c.want, p)
				}
				return
			}
			if !hasIssue(is, CheckCamera, c.issueObj) {
				t.Fatalf("want a %s issue for %q, got %v", CheckCamera, c.issueObj, is)
			}
		})
	}
}
