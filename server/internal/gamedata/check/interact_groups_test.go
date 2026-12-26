package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapsrc"
)

// P2-A19: quest/interact_groups. Each group's markers are INTERACT markers
// of its own map (CFG-X-MAP-REFS resolves marker_ids in the row's map_id:
// a missing marker, one of another map, or a marker of another kind is
// refused); a marker is in at most one group of its map and two groups
// never share a mechanic event (CFG-X-INTERACT-GROUP, the runtime's own
// rule in world/igroup).

const groupMarkers = "markers:\n" +
	"  - {id: int_a, marker_type: INTERACT, x_m: 3, y_m: 14, radius_m: 1}\n" +
	"  - {id: int_b, marker_type: INTERACT, x_m: 5, y_m: 14, radius_m: 1}\n" +
	"  - {id: int_c, marker_type: INTERACT, x_m: 7, y_m: 14, radius_m: 1}\n"

// groupMaps loads fx_square with markers int_a–int_c and fx_other (the
// same sample) with int_z only.
func groupMaps(t *testing.T) *mapsrc.Set {
	t.Helper()
	src, err := os.ReadFile(filepath.Join(repoMaps, "test_s05_square", "map.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	put := func(id, markers string) {
		text := strings.Replace(string(src), "map_id: test_s05_square", "map_id: "+id, 1)
		text = strings.Replace(text, "markers:\n", markers, 1)
		if err := os.MkdirAll(filepath.Join(dir, id), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, id, "map.yaml"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("fx_square", groupMarkers)
	put("fx_other", "markers:\n  - {id: int_z, marker_type: INTERACT, x_m: 3, y_m: 14, radius_m: 1}\n")
	reg, _, _ := repo(t)
	set, err := mapsrc.Load(reg, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Issues) != 0 {
		t.Fatalf("fixture maps: %v", set.Issues)
	}
	return set
}

// groupFixture is the interact_groups example with its first row on
// fx_square naming markers.
func groupFixture(t *testing.T, markers ...any) *fixture {
	f := newFixture(t).use("quest/interact_groups")
	f.setRows("quest/interact_groups", f.rows("quest/interact_groups")[:1])
	g := f.row("quest/interact_groups", 0)
	g["map_id"], g["marker_ids"] = "fx_square", markers
	return f
}

func runGroupMapRefs(t *testing.T, f *fixture) []Finding {
	t.Helper()
	ctx := f.context()
	ctx.Maps = groupMaps(t)
	c, _ := Default().Get(ExtraMapRefs)
	var out []Finding
	for _, fd := range c.Run(ctx) {
		if strings.Contains(fd.String(), "marker_ids") {
			out = append(out, fd)
		}
	}
	return out
}

func TestInteractGroupMarkersOnItsMapPass(t *testing.T) {
	f := groupFixture(t, "int_a", "int_b", "int_c")
	mustPass(t, runGroupMapRefs(t, f))
	mustPass(t, f.run(ExtraInteractGroup))
}

func TestInteractGroupMissingMarkerRejected(t *testing.T) {
	fs := runGroupMapRefs(t, groupFixture(t, "int_a", "int_missing"))
	mustFail(t, fs, ExtraMapRefs, "int_missing", "not found")
}

func TestInteractGroupMarkerOfAnotherMapRejected(t *testing.T) {
	fs := runGroupMapRefs(t, groupFixture(t, "int_a", "int_z"))
	mustFail(t, fs, ExtraMapRefs, "int_z", "not found", "fx_square")
}

func TestInteractGroupMarkerOfAnotherKindRejected(t *testing.T) {
	fs := runGroupMapRefs(t, groupFixture(t, "int_a", "extract_n"))
	mustFail(t, fs, ExtraMapRefs, "extract_n", "EXTRACTION")
}

func TestInteractGroupSharedMarkerOrMechanicRejected(t *testing.T) {
	f := groupFixture(t, "int_a", "int_b")
	second := deep(f.row("quest/interact_groups", 0)).(map[string]any)
	second["id"], second["group_id"], second["marker_ids"] = "grp_second", "grp_second", []any{"int_b", "int_c"}
	second["mechanic_event_id"] = "mech_second"
	f.setRows("quest/interact_groups", append(f.rows("quest/interact_groups"), second))
	mustFail(t, f.run(ExtraInteractGroup), ExtraInteractGroup, "grp_second", "int_b")

	second["marker_ids"] = []any{"int_c"}
	second["mechanic_event_id"] = f.row("quest/interact_groups", 0)["mechanic_event_id"]
	mustFail(t, f.run(ExtraInteractGroup), ExtraInteractGroup, "grp_second", "mechanic_event_id")
}
