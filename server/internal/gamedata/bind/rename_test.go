package bind

import "testing"

// DEC-2026-081 renames fields while the data line moves the data: the
// binders read the new name and fall back to the old one.
func TestRenamedFieldsReadBothSpellings(t *testing.T) {
	if intField(map[string]any{"node_lo": int64(3)}, "node_lo", "node_min") != 3 ||
		intField(map[string]any{"node_min": int64(4)}, "node_lo", "node_min") != 4 {
		t.Error("node_lo / node_min")
	}
	if asString(field(map[string]any{"pool_source": "CAVE_DI"}, "pool_source", "source_type")) != "CAVE_DI" {
		t.Error("pool_source")
	}
	row := map[string]any{"control_dr": []any{
		map[string]any{"dr_group": "ROOT", "reset_ms_ref": "x"},
		map[string]any{"dr_group": "HARD", "reset_ms_ref": "y"},
	}}
	got := hardDRGroup(row)
	if asString(asMap(got["control_dr"])["reset_ms_ref"]) != "y" {
		t.Errorf("control_dr list: %v", got["control_dr"])
	}
	if _, still := row["control_dr"].([]any); !still {
		t.Error("hardDRGroup modified the snapshot row")
	}
	m := map[string]any{"control_dr": map[string]any{"dr_group": "HARD"}}
	if asMap(hardDRGroup(m)["control_dr"])["dr_group"] != "HARD" {
		t.Error("control_dr mapping")
	}
}
