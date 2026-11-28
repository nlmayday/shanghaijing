package formal

import (
	"slices"
	"testing"
)

// DEC-2026-081 and DEC-2026-083 field renames and shape changes in the
// formal data/config.

func TestDec081SkillsInterruptByDamageBps(t *testing.T) {
	for _, r := range table(t, "skill/skills") {
		if _, old := r["interrupt_by_damage_pct"]; old {
			t.Errorf("skill %v still has interrupt_by_damage_pct", r["id"])
		}
		if _, ok := r["interrupt_by_damage_bps"]; !ok {
			t.Errorf("skill %v has no interrupt_by_damage_bps", r["id"])
		}
	}
}

func TestDec081ControlDRIsListByGroup(t *testing.T) {
	rules := table(t, "combat/combat_rules")[0]
	var groups []string
	for _, raw := range list(rules["control_dr"]) {
		row := obj(raw)
		groups = append(groups, str(row["dr_group"]))
		if len(list(row["step_ratios_fp_ref"])) == 0 || row["reset_ms_ref"] == nil {
			t.Errorf("control_dr row %v lacks steps or reset", row["dr_group"])
		}
	}
	slices.Sort(groups)
	if want := []string{"DISARM", "HARD", "ROOT", "SILENCE"}; !slices.Equal(groups, want) {
		t.Errorf("control_dr groups %v, want %v", groups, want)
	}
}

func TestDec081RoundingIsStepList(t *testing.T) {
	rules := table(t, "combat/combat_rules")[0]
	rows := list(rules["rounding"])
	if len(rows) == 0 {
		t.Fatal("rounding is not a step list")
	}
	for _, raw := range rows {
		row := obj(raw)
		if row["step"] == nil || row["mode"] == nil {
			t.Errorf("rounding row %v lacks step or mode", row)
		}
	}
}

func TestDec083SceneDamageCoefficients(t *testing.T) {
	rules := table(t, "combat/combat_rules")[0]
	want := map[string]int64{"PVE": 10000, "CAVE": 10000, "PVP": 9000, "VEIN_WAR": 9000, "DUEL": 9000}
	got := map[string]int64{}
	for _, raw := range list(rules["scene_modifiers"]) {
		row := obj(raw)
		got[str(row["scene_type"])] = paramNum(t, row["damage_coefficient_fp_ref"])
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("scene %s damage coefficient %d, want %d", k, got[k], v)
		}
	}
}

func TestDec083EquipmentTemplatesHaveNoBaseEPU(t *testing.T) {
	for _, r := range table(t, "item/equipment_templates") {
		if _, ok := r["base_epu"]; ok {
			t.Errorf("template %v still has base_epu; slots.base_epu is the only source", r["id"])
		}
	}
}

func TestDec081NodeRangeNames(t *testing.T) {
	for _, r := range table(t, "monster/monster_templates") {
		for _, old := range []string{"node_min", "node_max"} {
			if _, ok := r[old]; ok {
				t.Errorf("monster %v still has %s", r["id"], old)
			}
		}
		if r["node_lo"] == nil || r["node_hi"] == nil {
			t.Errorf("monster %v lacks node_lo/node_hi", r["id"])
		}
	}
	for _, r := range table(t, "loot/source_filters") {
		for _, raw := range list(r["quality_caps"]) {
			c := obj(raw)
			if _, ok := c["cave_tier_min"]; ok || c["cave_tier_lo"] == nil {
				t.Errorf("source filter %v quality cap %v: want cave_tier_lo", r["id"], c)
			}
		}
	}
}

func TestDec081QualityPoolSource(t *testing.T) {
	var got []string
	for _, r := range table(t, "loot/quality_pools") {
		if _, ok := r["source_type"]; ok {
			t.Errorf("pool %v still has source_type", r["id"])
		}
		got = append(got, str(r["pool_source"]))
	}
	slices.Sort(got)
	want := []string{"CAVE_DI", "CAVE_HUANG", "CAVE_TIAN", "CAVE_XUAN", "FIELD_ELITE", "NORMAL_FIELD",
		"REGION_BOSS", "TEAM_BOSS_FIELD_EVENT", "TEAM_BOSS_INSTANCE"}
	if !slices.Equal(got, want) {
		t.Errorf("pool_source values %v, want %v", got, want)
	}
}

func TestDec081LayerStatusMaxStacks(t *testing.T) {
	// DEC-2026-084 (ISS-113): flaw and vitality are single-layer; poison_dot
	// is LAYERS with three layers (04§7.3).
	want := map[string]int64{"sword_qi": 3, "synergy": 3, "steadfast": 1, "counter": 1,
		"flaw": 1, "vitality": 1, "poison_dot": 3}
	pending := map[string]bool{}
	for _, r := range table(t, "skill/status") {
		id := str(r["id"])
		if r["stack_rule"] != "LAYERS" {
			if want[id] != 0 {
				t.Errorf("status %s stack_rule %v, want LAYERS", id, r["stack_rule"])
			}
			continue
		}
		switch {
		case pending[id]:
			if _, ok := r["max_stacks"]; ok {
				t.Errorf("status %s: max_stacks has no source text, stays empty (ISSUES)", id)
			}
		case want[id] == 0:
			t.Errorf("LAYERS status %s is not covered by this test", id)
		default:
			if r["max_stacks"] == nil || ival(t, r["max_stacks"]) != want[id] {
				t.Errorf("status %s max_stacks %v, want %d", id, r["max_stacks"], want[id])
			}
		}
	}
}
