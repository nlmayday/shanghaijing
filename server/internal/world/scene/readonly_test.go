package scene_test

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// rowOnly is a handler of skill-level mechanism rows that only the skill's
// module reads (single_target_factor, consume_target_status_bonus, ...).
type rowOnly struct{ api.BaseEffect }

func (rowOnly) ReadOnlyRow() bool { return true }

// appliedRows casts 破军斩 (qmj_a3) and 断岳 (qmj_s1, on the dummy) with
// handlers h on their mechanism rows and returns the effect IDs of
// combat.effect.applied.
func appliedRows(t *testing.T, h api.EffectHandler) (ids []string, flaw int) {
	t.Helper()
	reg := registry(t, nil, map[api.HandlerID]api.EffectHandler{"single_target_factor": h, "consume_target_status_bonus": h})
	r := newBehaveRig(t, behaveOpts{reg: reg})
	r.castFully("qmj_a3")
	r.tick(r.cast("qmj_s1", r.dummy.ID, 0))
	r.ticks(40)
	for _, ev := range r.ev.named("combat.effect.applied") {
		ids = append(ids, field(ev, "effect_id").Str)
	}
	return ids, r.sc.Stacks(nil, r.pl, "flaw")
}

// A handler declaring its rows read only (api.ReadOnlyRow) keeps the
// generic behaviour from applying them: no combat.effect.applied for 破军斩's
// single-target row or 断岳's 破绽 row, and no 破绽 on the caster. A handler
// without the declaration keeps the generic placement (P1-A17 ①).
func TestReadOnlyRowsNotApplied(t *testing.T) {
	ids, flaw := appliedRows(t, rowOnly{})
	if len(ids) != 0 || flaw != 0 {
		t.Fatalf("read-only rows applied: %v, 破绽 on the caster %d", ids, flaw)
	}
	ids, _ = appliedRows(t, api.BaseEffect{})
	if !slices.Contains(ids, "qmj_a3_single_target") || !slices.Contains(ids, "qmj_s1_flaw_burst") {
		t.Fatalf("ordinary handler rows applied %v", ids)
	}
}
