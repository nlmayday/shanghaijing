package timeline

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// DEC-2026-150: another skill may start during the basic attack's recovery
// and cuts it short; the basic attack itself still waits for the cast in
// progress, and no other skill's recovery is cut.
func TestSkillCutsBasicRecovery(t *testing.T) {
	p, f := loadKernel(t)
	a := fixedFighter(f, "a", 0, 100, 1<<40)
	a.BasicAttack = skill.Contract{SkillID: "b0", Route: skill.RouteBasic, Windup: 150, CommitAt: 150, Recovery: 150,
		Cooldown: 800, Coefficient: 10000, ChargeCount: 1}
	s1 := instant("s1", 10000, 700)
	a.SkillBar = []skill.Contract{s1}
	a.Policy = Policy{Kind: PolicyPriority, Priority: []build.SkillID{"s1"}}
	res, err := Run(p, pve(20_000), append([]Combatant{a}, dummies(f, 1)...))
	if err != nil {
		t.Fatal(err)
	}
	var basicCommits []num.Millis
	cut := false
	for _, e := range res.Events {
		if e.Source != "a" {
			continue
		}
		if e.Kind == EventCommit && e.Skill == "b0" {
			basicCommits = append(basicCommits, e.At)
		}
		if e.Kind == EventCast && e.Skill == "s1" && len(basicCommits) > 0 {
			c := basicCommits[len(basicCommits)-1]
			cut = cut || (e.At > c && e.At < c+150)
		}
	}
	if len(basicCommits) == 0 {
		t.Fatal("the basic attack never committed")
	}
	if !cut {
		t.Fatal("no skill started during a basic attack's recovery")
	}
}
