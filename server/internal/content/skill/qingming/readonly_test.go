package qingming_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/combattest"
)

// The skill-level mechanism rows are read by the skill modules only: a cast
// never applies them as effects, so no combat.effect.applied names them
// (api.ReadOnlyRow), while the real effects (破绽, 剑气) are reported.
func TestMechanismRowsAreNotApplied(t *testing.T) {
	rows := []api.EffectID{"qmj_a3_single_target", "qmj_s1_flaw_burst", "qmj_s2_flaw_required", "qmj_q1_sword_qi", "qmj_q1_single_target"}
	f := fixture(t, nil)
	sha := caster(f, manualSha, "qmj_a3", "qmj_s1", "qmj_s2")
	d := dummy(f, east(2000))
	formFlaw(t, f, sha, d)
	castAt(t, f, sha, "qmj_s2", combattest.Aim{Target: d})
	castAt(t, f, sha, "qmj_s1", combattest.Aim{Target: d})
	castAt(t, f, sha, "qmj_a3", combattest.Aim{Facing: 0})
	qing := caster(f, manualQing, "qmj_q1")
	basicHit(t, f, qing, d)
	castAt(t, f, qing, "qmj_q1", combattest.Aim{})
	if len(hitsBy(f, sha, "qmj_s1")) != 1 || len(hitsBy(f, qing, "qmj_q1")) != 1 {
		t.Fatal("the casts did not settle")
	}
	for _, e := range f.Events() {
		if e.Event.Name != "combat.effect.applied" {
			continue
		}
		for _, r := range rows {
			if e.Event.Ref.Effect == r {
				t.Fatalf("mechanism row %s applied: %+v", r, e)
			}
		}
	}
	if len(applied(f, d, "qmj_sha_lianqi")) == 0 || len(applied(f, qing, "qmj_qing_lianqi")) == 0 {
		t.Fatal("破绽 or 剑气 not reported")
	}
}
