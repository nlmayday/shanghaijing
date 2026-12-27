package scene_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// P2-S07e (ISS-329): a player inside a heavy cast's warning at its windup
// start who stands outside it at the commit dodged a heavy hit: the loop
// reports the mechanic fact mech_heavy_hit_dodged for the quest objectives
// and the panel action HEAVY_HIT_DODGED to a tutorial step waiting for it.
// Outside at the start, or still inside at the commit, is no dodge.

type dodgeRig struct {
	*aiRig
	facts []scene.QuestFact
	tuts  []port.TutorialFact
}

func newDodgeRig(t *testing.T) *dodgeRig {
	t.Helper()
	d := &dodgeRig{}
	d.aiRig = newAIRig(t, aiOpts{template: "m104", skill: "e01_m104", homeDX: 3000, mut: func(c *scene.Config) {
		c.Quests = &scene.QuestConfig{Reload: func(port.CharacterID) {},
			Record: func(f scene.QuestFact) { d.facts = append(d.facts, f) }}
		c.Tutorials = &scene.TutorialConfig{Record: func(_ port.CharacterID, f port.TutorialFact) { d.tuts = append(d.tuts, f) }}
	}})
	for _, c := range []port.CharacterID{9, 8} {
		d.sc.QuestsLoaded(d.next(), c, port.QuestLog{Version: 1,
			Watches: []port.QuestWatch{{Kind: port.QuestMechanic, Ref: port.MechanicHeavyHitDodged}}}, nil)
		d.sc.TutorialLoaded(d.next(), c, port.TutorialState{Version: 1,
			Watch: port.TutorialWatch{Step: "s", Completion: port.TutorialPanel, Action: port.TutorialActionHeavyDodge}})
	}
	return d
}

func (d *dodgeRig) next() zone.Tick { return zone.Tick{Seq: d.n + 1, At: num.Millis(50 * (d.n + 1))} }

// windup ticks until the elite starts its heavy cast and returns whether
// it did.
func (d *dodgeRig) windup() bool {
	for range 100 {
		d.tick()
		if d.mob.Cast.Active && d.mob.Cast.Skill == "e01_m104" {
			return true
		}
	}
	return false
}

// commit ticks until the cast is over.
func (d *dodgeRig) commit() {
	for range 60 {
		if !d.mob.Cast.Active {
			return
		}
		d.tick()
	}
}

func TestHeavyDodgeReported(t *testing.T) {
	d := newDodgeRig(t)
	if !d.windup() {
		t.Fatal("the elite never started e01_m104")
	}
	if !d.mob.Cast.Heavy {
		t.Fatal("e01_m104 is not a heavy cast (skills.yaml tags)")
	}
	d.sc.Place(d.pl, geom.Pt{X: start - 6000, Y: start}) // out of the 4 m fan before the commit
	d.commit()
	if len(d.facts) != 1 || d.facts[0].Character != 9 || d.facts[0].Kind != port.QuestMechanic ||
		d.facts[0].Ref != port.MechanicHeavyHitDodged || d.facts[0].Map != "w01" || d.facts[0].Root == 0 {
		t.Fatalf("quest facts %+v", d.facts)
	}
	if len(d.tuts) != 1 || d.tuts[0].Kind != port.TutorialPanel || d.tuts[0].Ref != port.TutorialActionHeavyDodge {
		t.Fatalf("tutorial facts %+v", d.tuts)
	}
}

// Still inside at the commit is a hit, not a dodge; the far player (never
// inside) dodged nothing.
func TestHeavyDodgeNotWhenStayingOrNeverInside(t *testing.T) {
	d := newDodgeRig(t)
	if !d.windup() {
		t.Fatal("the elite never started e01_m104")
	}
	d.commit()
	if len(d.facts) != 0 || len(d.tuts) != 0 {
		t.Fatalf("facts %+v tutorial %+v without a dodge", d.facts, d.tuts)
	}
}

// ISS-369④ (总指挥 2026-12-28, option B): only a monster's heavy hit hands
// out the dodge fact; dodging a player's heavy skill (qmj_s1, qmj_s2 under
// P4's attack modes) is no quest or tutorial dodge. Until P4 no player is
// hostile to a player (hit.Enemies), so the live loop cannot yet watch a
// player in a player's warning: the rig turns the elite into a player
// after its windup started, which is that case at the commit.
func TestHeavyDodgeOnlyFromMonsters(t *testing.T) {
	d := newDodgeRig(t)
	if !d.windup() {
		t.Fatal("the elite never started e01_m104")
	}
	d.mob.Kind, d.mob.Character = entity.Player, 77 // the heavy caster is a player now
	d.sc.Place(d.pl, geom.Pt{X: start - 6000, Y: start})
	d.commit()
	if len(d.facts) != 0 || len(d.tuts) != 0 {
		t.Fatalf("a player's heavy hit dodged: facts %+v tutorial %+v", d.facts, d.tuts)
	}
}

// Walking into the fan after the windup started and out again is not a
// dodge: only the players inside at the start are watched.
func TestHeavyDodgeNotWhenOutsideAtStart(t *testing.T) {
	d := newDodgeRig(t)
	if !d.windup() {
		t.Fatal("the elite never started e01_m104")
	}
	d.sc.Place(d.p2, geom.Pt{X: start + 1000, Y: start}) // into the fan during the windup
	d.tick()
	d.sc.Place(d.p2, geom.Pt{X: start, Y: start + 100_000}) // and out again
	d.commit()
	for _, f := range d.facts {
		if f.Character == 8 {
			t.Fatalf("player outside at the start reported %+v", f)
		}
	}
}
