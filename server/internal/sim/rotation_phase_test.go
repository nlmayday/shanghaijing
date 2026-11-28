package sim

import (
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// rotationPhaseSeeds is enough seeds that a fixed phase would be caught.
const rotationPhaseSeeds = 24

// DEC-2026-103 ②: the 60 s dummy's first swing is spread by seed over one
// swing interval (a step multiple in [0, interval)), drawn from the platform
// random source: the same seed gives the same phase, different seeds cover
// different phases, and the striker starts at 0.
func TestRotationDummyPhaseBySeed(t *testing.T) {
	e := formalCombat(t)
	seen := map[num.Millis]bool{}
	for i := range rotationPhaseSeeds {
		s := runSpec{Kind: kindRotation, Key: "zyw_xue", Seed: runSeed(1, "zyw_xue", i)}
		_, cs, err := e.rotationSetup(s)
		if err != nil {
			t.Fatal(err)
		}
		a, d := cs[0], cs[1]
		interval := skill.BasicInterval(e.Kit.Params.Skill, d.BasicAttack.Cooldown, num.BPS(d.Panel.Stats[attr.StatAttackSpeed].Effective), 0)
		if a.StartAt != 0 {
			t.Errorf("striker StartAt %d, want 0", a.StartAt)
		}
		if d.StartAt < 0 || d.StartAt >= interval || d.StartAt%e.Kit.Params.Step != 0 {
			t.Errorf("seed %d: dummy phase %d outside [0, %d) step %d", i, d.StartAt, interval, e.Kit.Params.Step)
		}
		_, again, _ := e.rotationSetup(s)
		if again[1].StartAt != d.StartAt {
			t.Errorf("seed %d: phase %d then %d", i, d.StartAt, again[1].StartAt)
		}
		seen[d.StartAt] = true
	}
	if len(seen) < rotationPhaseSeeds/3 {
		t.Errorf("%d seeds gave only %d distinct dummy phases", rotationPhaseSeeds, len(seen))
	}
}

// The rotation report states the phase averaging (DEC-2026-103 ②).
func TestRotationReportStatesPhase(t *testing.T) {
	r, err := Rotation(formalCombat(t), CombatOptions{Seed: 1, Seeds: 2})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(r.Notes, "\n"), "挥击相位") {
		t.Errorf("rotation notes do not state the dummy phase: %v", r.Notes)
	}
}
