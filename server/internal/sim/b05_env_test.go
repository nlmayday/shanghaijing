package sim

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
)

// The positional inputs of the combat simulations come from the
// configuration (P1-A21 request ③④): the body radius is WORLD-RUNTIME-V1
// world_runtime.body_radius_m (ISS-169), the far start COMBAT-MATRIX-V1
// duels.far_start_m, and every assembled ruler body walks at the
// CLASS-BASE-STATS-V1 base_move_speed_mm_s carried by its bare body.
func TestCombatEnvSpaceInputs(t *testing.T) {
	e := formalCombat(t)
	if e.BodyRadius != 500 || e.Matrix.Duels.FarStart != 10_000 {
		t.Errorf("body radius %d, far start %d; want 500 and 10000 mm", e.BodyRadius, e.Matrix.Duels.FarStart)
	}
	for _, mi := range e.Matrix.Manuals {
		f, err := e.fighter(mi.Manual, "G1", endMid, "a", 0)
		if err != nil {
			t.Fatal(err)
		}
		// 4500 mm/s, scaled by the class (body cultivators 4275, beast
		// tamers 4725 in the formal configuration).
		v := f.Panel.Stats[attr.StatMoveSpeed].Effective
		if v < 4000 || v > 5000 {
			t.Errorf("%s panel MOVE_SPEED %d, want about 4500", mi.Manual, v)
		}
		if f.Snapshot != nil && attr.EffectiveMoveSpeed(*f.Snapshot) != v {
			t.Errorf("%s effective move speed %d, panel %d", mi.Manual, attr.EffectiveMoveSpeed(*f.Snapshot), v)
		}
	}
}
