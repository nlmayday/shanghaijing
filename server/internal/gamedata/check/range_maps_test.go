package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapbake"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapsrc"
)

// P1-D15 follow-up (总指挥 2026-12-29): test range maps (map_type
// TEST_RANGE) are pinned in the stage scope list's range_maps, apart from
// the open-world maps, and CFG-X-MAP-BAKE bakes them with every rule.

// rangeSet is mapSet plus the repository's test_range, with fx_square
// edited by edit.
func rangeSet(t *testing.T, edit func(string) string) *mapsrc.Set {
	t.Helper()
	base := mapSet(t, edit)
	fx, _ := base.Map("fx_square")
	dir := filepath.Dir(filepath.Dir(fx.File))
	src, err := os.ReadFile(filepath.Join(repoMaps, "test_range", "map.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "test_range"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "test_range", "map.yaml"), src, 0o644); err != nil {
		t.Fatal(err)
	}
	reg, _, _ := repo(t)
	set, err := mapsrc.Load(reg, dir)
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func runScopeBake(t *testing.T, set *mapsrc.Set, s *Scope) []Finding {
	t.Helper()
	ctx := mapFixture(t).context()
	ctx.Maps, ctx.Scope = set, s
	c, _ := Default().Get(ExtraMapBake)
	if r := c.Requires(ctx); r != "" {
		t.Fatalf("map bake check disabled: %s", r)
	}
	return c.Run(ctx)
}

func rangePin(t *testing.T, set *mapsrc.Set, id string) ScopeMap {
	t.Helper()
	m, _ := set.Map(id)
	src, err := os.ReadFile(m.File)
	if err != nil {
		t.Fatal(err)
	}
	res, err := mapbake.Bake(src, mapbake.Rules{})
	if err != nil {
		t.Fatal(err)
	}
	return ScopeMap{ID: id, NavmeshVersion: m.NavmeshVersion, BakeContentHash: contentHashOf(t, res.Bake)}
}

func TestRangeMapPinned(t *testing.T) {
	set := rangeSet(t, nil)
	if m, _ := set.Map("test_range"); m.Type != mapsrc.TypeTestRange {
		t.Fatalf("test_range type %q", m.Type)
	}
	pin := rangePin(t, set, "test_range")
	mustPass(t, runScopeBake(t, set, &Scope{RangeMaps: []ScopeMap{pin}}))

	bad := pin
	bad.BakeContentHash = strings.Repeat("0", 64)
	mustFail(t, runScopeBake(t, set, &Scope{RangeMaps: []ScopeMap{bad}}), ExtraMapBake, "test_range", "bake_content_hash")
}

// The two lists keep their kinds apart by map_type: an untyped map is no
// range map, a test range is no open-world map.
func TestRangeMapTypeKeptApart(t *testing.T) {
	set := rangeSet(t, nil)
	fx := bakeScope(t, set, "fx_square")
	mustFail(t, runScopeBake(t, set, &Scope{RangeMaps: []ScopeMap{fx}}), ExtraMapBake, "fx_square", "TEST_RANGE")
	rng := rangePin(t, set, "test_range")
	mustFail(t, runScopeBake(t, set, &Scope{Maps: []ScopeMap{rng}}), ExtraMapBake, "test_range", "TEST_RANGE")
}

// A world/maps row may not name a test range field, by its type and
// whatever its ID.
func TestMapRefsRejectTestRangeType(t *testing.T) {
	set := mapSet(t, func(s string) string {
		return strings.Replace(s, "navmesh_version: 1", "navmesh_version: 1\nmap_type: TEST_RANGE", 1)
	})
	mustFail(t, runMaps(mapFixture(t), set, ExtraMapRefs), ExtraMapRefs, "fx_square", "TEST_RANGE")
}

// The repository pins its test range.
func TestRepositoryScopePinsTestRange(t *testing.T) {
	s, err := LoadScope(filepath.Join("..", "..", "..", "..", "data", "schema"))
	if err != nil || s == nil {
		t.Fatalf("scope: %v", err)
	}
	for _, m := range s.RangeMaps {
		if m.ID == "test_range" {
			return
		}
	}
	t.Fatalf("range_maps %v has no test_range", s.RangeMaps)
}
