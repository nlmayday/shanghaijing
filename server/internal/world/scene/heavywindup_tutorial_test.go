package scene_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// ISS-223 (总指挥 2026-12-28): the elite-warning tutorial starts the first
// time the player becomes the target of a monster's heavy cast that
// carries a warning (skills.yaml: a heavy tag and a telegraph_asset). The
// loop reports the trigger fact HEAVY_WINDUP_TARGETED at the windup start
// for the cast's target only, and only while the player's tutorial still
// lists that trigger; the domain starts the flow once and drops the
// trigger from the state it hands back.

type windupTut struct {
	char port.CharacterID
	fact port.TutorialFact
}

type windupRig struct {
	*aiRig
	tuts  []windupTut
	skill build.SkillID
	first uint64 // root of a cast already running when the tutorial loaded
}

func newWindupRig(t *testing.T, template string, skill build.SkillID) *windupRig {
	t.Helper()
	w := &windupRig{skill: skill}
	w.aiRig = newAIRig(t, aiOpts{template: template, skill: skill, homeDX: 3000, mut: func(c *scene.Config) {
		c.Tutorials = &scene.TutorialConfig{Record: func(ch port.CharacterID, f port.TutorialFact) {
			w.tuts = append(w.tuts, windupTut{ch, f})
		}}
	}})
	for _, c := range []port.CharacterID{9, 8} {
		w.load(c, 1, []string{port.TutorialHeavyWindup})
	}
	// The rig's first tick may already have started a cast, before the
	// tutorial was loaded: the tests count from the next windup.
	if w.mob.Cast.Active {
		w.first = w.mob.Cast.Root
	}
	return w
}

func (w *windupRig) load(c port.CharacterID, version int64, triggers []string) {
	w.sc.TutorialLoaded(zone.Tick{Seq: w.n + 1, At: num.Millis(50 * (w.n + 1))}, c,
		port.TutorialState{Version: version, Watch: port.TutorialWatch{Triggers: triggers}})
}

// windup ticks until the monster starts a new cast of its skill (a root
// other than after) and returns its root, 0 when it never does.
func (w *windupRig) windup(after uint64) uint64 {
	for range 600 {
		w.tick()
		if c := w.mob.Cast; c.Active && c.Skill == w.skill && c.Root != after {
			return c.Root
		}
	}
	return 0
}

func (w *windupRig) triggers() []windupTut {
	var out []windupTut
	for _, x := range w.tuts {
		if x.fact.Kind == port.TutorialHeavyWindup {
			out = append(out, x)
		}
	}
	return out
}

// An ordinary monster's bite (no heavy tag) aimed at the player is no
// trigger.
func TestHeavyWindupTutorialNotFromOrdinaryMonster(t *testing.T) {
	w := newWindupRig(t, "m101", "n01_bite")
	if w.windup(w.first) == 0 {
		t.Fatal("the fox never bit")
	}
	if w.mob.Cast.Target != w.pl.ID {
		t.Fatalf("bite aimed at %d, want the player %d", w.mob.Cast.Target, w.pl.ID)
	}
	if got := w.triggers(); len(got) != 0 {
		t.Fatalf("ordinary monster triggered the elite warning: %+v", got)
	}
}

// The elite's heavy fan (e01_m104: feel.hit_heavy + fx_telegraph_sector)
// aimed at the player triggers once at its windup start, for its target
// only (the other player, also still waiting for the trigger, gets none);
// once the state comes back without the trigger the next windup is none.
func TestHeavyWindupTutorialOnFirstWindupOnly(t *testing.T) {
	w := newWindupRig(t, "m104", "e01_m104")
	root := w.windup(w.first)
	if root == 0 {
		t.Fatal("the elite never started e01_m104")
	}
	for range 3 {
		w.tick() // the rest of the windup reports nothing more
	}
	got := w.triggers()
	if len(got) != 1 || got[0].char != 9 || got[0].fact.Ref != "" {
		t.Fatalf("trigger facts %+v, want one for character 9", got)
	}
	w.load(9, 2, nil) // the domain started the flow: no trigger left
	if w.windup(root) == 0 {
		t.Fatal("the elite never cast e01_m104 again")
	}
	if got := w.triggers(); len(got) != 1 {
		t.Fatalf("second windup triggered again: %+v", got)
	}
}

// A heavy windup aimed at someone else does not trigger the bystander:
// the elite targets the near player (9); the far one (8) is never told.
func TestHeavyWindupTutorialNotForBystander(t *testing.T) {
	w := newWindupRig(t, "m104", "e01_m104")
	w.load(9, 2, nil) // the target has no trigger left
	if w.windup(w.first) == 0 {
		t.Fatal("the elite never started e01_m104")
	}
	if got := w.triggers(); len(got) != 0 {
		t.Fatalf("a windup at another player triggered: %+v", got)
	}
}
