package scene_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/world/loot"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// ISS-330 (controller 2026-12-25): a kill of the tutorial fox m101_tut,
// settled with the formal loot rules (its tutorial profile), is a legal
// kill for the tutorial's kill step: the killer is eligible and the step
// gets LEGAL_KILL for m101_tut. The plan drops nothing on the ground and
// grants no cultivation.
func TestTutorialFoxKillIsLegalAndDropsNothing(t *testing.T) {
	combatKit(t) // loads formalCombat
	rules, err := loot.RulesFrom(formalCombat.snap)
	if err != nil {
		t.Fatal(err)
	}
	if rules.Monsters["m101_tut"] != "tutorial" {
		t.Fatalf("m101_tut loot profile %q, want tutorial", rules.Monsters["m101_tut"])
	}
	var l tutorialLog
	var g *groundRig
	g = newGroundRig(t, withTutorials(&l), func(c *scene.Config) {
		c.Loot = loot.NewBook(loot.NewPlanner(rules), id.NewSequence(1000), 5000)
		c.SettleKill = func(p lootplan.Plan) { g.plans = append(g.plans, p) }
	})
	g.dummy.Template = "m101_tut"
	g.sc.TutorialLoaded(gnow(g), 9, port.TutorialState{Version: 1, Update: &pb.TutorialStepUpdate{FlowId: "tut_forced"},
		Watch: port.TutorialWatch{Step: "tut_forced_kill", Completion: port.TutorialKill, Targets: []string{"m101_tut"}}})
	g.killDummy(t)
	if len(g.plans) != 1 {
		t.Fatalf("%d settlement plans, want 1", len(g.plans))
	}
	p := g.plans[0]
	if p.Source.MonsterTemplateID != "m101_tut" || len(p.Attribution.Eligible) != 1 || p.Attribution.Eligible[0] != int64(g.pl.Character) {
		t.Fatalf("plan source %+v attribution %+v", p.Source, p.Attribution)
	}
	if len(p.Drops) != 0 {
		t.Fatalf("tutorial fox dropped %d instances", len(p.Drops))
	}
	for _, gr := range p.Grants {
		if gr.Cultivation != 0 {
			t.Fatalf("tutorial fox granted cultivation %+v", gr)
		}
	}
	g.sc.KillSettled(zone.Tick{Seq: g.n + 1, At: g.at()}, p.DeathEvent, lootplan.SettleResult{DeathEvent: p.DeathEvent}, nil)
	// The fact carries where the killer stood (ISS-331: the tutorial weapon
	// drops at the player's feet).
	pos := g.pl.Move.Pos()
	want := port.TutorialFact{Kind: port.TutorialKill, Ref: "m101_tut",
		At: port.TutorialSpot{MapID: "w01", MapInstance: "w01", XMM: int32(pos.X), YMM: int32(pos.Y)}}
	if len(l.facts) != 1 || l.facts[0] != want {
		t.Fatalf("facts %v, want [%v]", l.facts, want)
	}
}

// ISS-411②: a GM-spawned fox's kill moves no regular character's tutorial
// (a test account's still moves).
func TestGMSpawnedFoxKillMovesOnlyTestTutorials(t *testing.T) {
	combatKit(t)
	rules, err := loot.RulesFrom(formalCombat.snap)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []bool{false, true} {
		var l tutorialLog
		var g *groundRig
		g = newGroundRig(t, withTutorials(&l), func(c *scene.Config) {
			c.Loot = loot.NewBook(loot.NewPlanner(rules), id.NewSequence(1000), 5000)
			c.SettleKill = func(p lootplan.Plan) { g.plans = append(g.plans, p) }
		})
		g.dummy.Template, g.dummy.GMSpawned = "m101_tut", true
		g.pl.Profile.TestAccount = test
		g.sc.TutorialLoaded(gnow(g), 9, port.TutorialState{Version: 1, Update: &pb.TutorialStepUpdate{FlowId: "tut_forced"},
			Watch: port.TutorialWatch{Step: "tut_forced_kill", Completion: port.TutorialKill, Targets: []string{"m101_tut"}}})
		g.killDummy(t)
		if len(g.plans) != 1 {
			t.Fatalf("%d plans", len(g.plans))
		}
		p := g.plans[0]
		g.sc.KillSettled(zone.Tick{Seq: g.n + 1, At: g.at()}, p.DeathEvent, lootplan.SettleResult{DeathEvent: p.DeathEvent}, nil)
		if want := map[bool]int{false: 0, true: 1}[test]; len(l.facts) != want {
			t.Errorf("test account %v: facts %v, want %d", test, l.facts, want)
		}
	}
}
