package mapdata_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapbake"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
)

// P1-D15 follow-up (总指挥 2026-12-29): a bake typed TEST_RANGE loads as a
// test range field without a world/maps row, and only that way.

func rangeBake(t *testing.T) (bake, src []byte) {
	t.Helper()
	src = readFile(t, filepath.Join(repoRoot, "data", "maps", "test_range", "map.yaml"))
	res, err := mapbake.Bake(src, mapbake.Rules{})
	if err != nil {
		t.Fatal(err)
	}
	return res.Bake, src
}

func TestLoadTestRange(t *testing.T) {
	bake, src := rangeBake(t)
	m, err := mapdata.LoadTestRange(bake, src)
	if err != nil {
		t.Fatal(err)
	}
	if m.ID() != "test_range" || m.Type() != mapdata.TypeTestRange || !m.IsTestRange() {
		t.Fatalf("id %q type %q", m.ID(), m.Type())
	}
	if m.Size() != (mapdata.Point{X: 100_000, Y: 100_000}) || len(m.SpawnPoints()) != 1 {
		t.Fatalf("size %v spawn points %v", m.Size(), m.SpawnPoints())
	}
	if _, err := mapdata.LoadTestRange(bake, append(src, []byte("# edited\nblockers: [x]\n")...)); err == nil {
		t.Fatal("source hash not checked")
	}
}

func TestOpenWorldLoadRefusesTestRange(t *testing.T) {
	bake, src := rangeBake(t)
	scene, err := mapdata.SceneOf(fakeMapConfig("test_range", "FIELD", 1), "test_range")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mapdata.Load(bake, mapdata.Options{Scene: scene, Source: src}); !errors.Is(err, mapdata.ErrTestRange) {
		t.Fatalf("open-world load of a test range: %v", err)
	}
}

func TestLoadTestRangeRefusesOpenWorldBake(t *testing.T) {
	if _, err := mapdata.LoadTestRange(readFile(t, filepath.Join(sampleDir, "expected.bake.json")), nil); !errors.Is(err, mapdata.ErrTestRange) {
		t.Fatalf("untyped bake loaded as a test range: %v", err)
	}
	if sample(t).IsTestRange() {
		t.Fatal("the sample map is not a test range")
	}
}
