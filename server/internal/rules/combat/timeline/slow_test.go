package timeline

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// 04 §8.2 风缚场 as the formal configuration binds it (DEC-2026-092: a
// negative MOVE_SPEED_BONUS): the target's effective move speed drops by
// 30% for 4 s from the commit, then recovers.
func TestWindBindSlowFromFormalConfig(t *testing.T) {
	p, f := loadKernel(t)
	m := manual(t, "wly_feng")
	c := striker(f, m, 10000)
	c.BasicAttack = skill.Contract{}
	c.SkillBar = c.SkillBar[2:] // 风缚场 only (0.5 s windup)
	d := woodDummy(f, m)
	d.Panel.Stats[attr.StatMoveSpeed] = attr.StatValue{Stat: attr.StatMoveSpeed, Effective: 5000}
	r := started(t, p, manualScenario(m, 6000), c, d)
	z := unitOf(t, r, "z")
	stepUntil(t, r, 600)
	if v := attr.EffectiveMoveSpeed(z.snap); v != 3500 {
		t.Errorf("move speed %d under 风缚场, want 5000 × 70%% = 3500", v)
	}
	stepUntil(t, r, 4600)
	if v := attr.EffectiveMoveSpeed(z.snap); v != 5000 {
		t.Errorf("move speed %d after the slow, want 5000", v)
	}
}
