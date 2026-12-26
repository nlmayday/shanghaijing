package schema

import "testing"

// P2-C12 (总指挥 2026-12-26): skill/effects carries the ground area early-end
// switches end_on_caster_death and end_on_caster_leave (booleans, defaults
// false and true in the loader), only on rows with a duration.
func TestP2C12AreaEndSwitches(t *testing.T) {
	reg := repoRegistry(t)
	set := func(kv map[string]any) func(map[string]any) {
		return func(r map[string]any) {
			for k, v := range kv {
				r[k] = v
			}
		}
	}
	if got := rowCaseAt(t, reg, "skill/effects", 0, set(map[string]any{"end_on_caster_death": true, "end_on_caster_leave": false})); len(got) != 0 {
		t.Fatalf("switches on a timed row rejected: %v", got)
	}
	for name, mutate := range map[string]func(map[string]any){
		"not a boolean": set(map[string]any{"end_on_caster_death": "yes"}),
		"no duration":   both(set(map[string]any{"end_on_caster_leave": false}), del("duration_ms", "tick_interval_ms", "status_id")),
	} {
		if got := rowCaseAt(t, reg, "skill/effects", 0, mutate); len(got) == 0 {
			t.Errorf("%s: accepted", name)
		}
	}
}
