package check

import "testing"

// highestFixture adds a HIGHEST status with the given map-change handling.
func highestFixture(t *testing.T, onMapChange string) *fixture {
	f := newFixture(t).use("skill/status")
	f.setRows("skill/status", append(f.rows("skill/status"), map[string]any{
		"id": "slow", "display_name_key": "loc.status.slow.name", "status_id": "slow",
		"category": "SLOW", "stack_rule": "HIGHEST", "dispel_level": "NORMAL_CLEANSE",
		"end_rules": []any{"EXPIRE"}, "super_armor_immune": false,
		"death_map_change": map[string]any{"on_death": "REMOVE", "on_map_change": onMapChange}}))
	return f
}

// ISS-273②（总指挥裁决 2026-12-08）：较弱来源的实例还不随换图与存档带走，
// 实现之前 HIGHEST 状态不能标换图保留。
func TestHighestStatusMayNotKeepOnMapChange(t *testing.T) {
	if fs := highestFixture(t, "REMOVE").run(ExtraStatusStacks); len(fs) != 0 {
		t.Fatalf("unexpected findings:\n%s", findingsText(fs))
	}
	mustFail(t, highestFixture(t, "KEEP").run(ExtraStatusStacks), ExtraStatusStacks, "slow", "HIGHEST", "on_map_change")
}
