package combattest

import (
	"math"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// ISS-330 (controller 2026-12-25): a brand-new character (炼气初期, node 1,
// no equipment, its class's first manual) using only its basic attack
// beats the tutorial foxes m101_tut and never comes close to dying, also
// when two attack at once. Real combat pipeline: formal configuration,
// the map loop's scene, monster AI and the single damage pipeline.

const (
	// tutorialSafeHPBps is the HP floor the new character must keep: half
	// of its maximum, the safety margin the controller asked for.
	tutorialSafeHPBps = 5000
	// fightCapMs bounds one fight; a new character that cannot kill a fox
	// in this long fails the test. 60 s again after the ISS-350 follow-up
	// (controller 2026-12-26): m101_tut keeps its pre-ISS-350 HP (template
	// hp_fp_override), the normal-monster ×1.5 does not apply to it.
	fightCapMs num.Millis = 60_000
	// pollMs is how often the test re-submits the basic attack (a refused
	// submit while a cast is running is ignored).
	pollMs num.Millis = 50
	// foxGap is how far a fox stands from the character: inside the bite
	// range (2 m) and every class's basic attack range.
	foxGap num.Millimetres = 1500
)

// tutorialClasses are the four sects a new character may pick.
var tutorialClasses = []string{"qmj", "zyw", "bcd", "wly"}

// tutorialWaves is the kill sequence: one fox, another, two at once, then
// the whole tutorial point (4, everyone a player walking into the circle
// wakes). HP is never refilled between them (only the natural regen).
var tutorialWaves = [][]api.Vec2{
	{{X: foxGap}},
	{{X: -foxGap}},
	{{X: foxGap}, {X: -foxGap}},
	{{X: foxGap}, {X: -foxGap}, {Y: foxGap}, {Y: -foxGap}},
}

func TestTutorialFoxNeverKillsNewCharacter(t *testing.T) {
	for _, class := range tutorialClasses {
		t.Run(class, func(t *testing.T) {
			low, maxHP := fightWaves(t, class, "m101_tut")
			if low*num.BPSScale < maxHP*tutorialSafeHPBps {
				t.Fatalf("%s fell to %d of %d HP (%.1f%%), under the %d bps floor", class, low, maxHP,
					100*float64(low)/float64(maxHP), tutorialSafeHPBps)
			}
			t.Logf("%s: lowest HP %d of %d (%.1f%%) over %d tutorial foxes", class, low, maxHP,
				100*float64(low)/float64(maxHP), foxCount())
		})
	}
}

func foxCount() int {
	n := 0
	for _, w := range tutorialWaves {
		n += len(w)
	}
	return n
}

// fightWaves runs tutorialWaves of monster against a fresh node-1 caster of
// class with its basic attack only and returns its lowest HP and its max.
func fightWaves(t *testing.T, class, monster string) (low, maxHP int64) {
	t.Helper()
	f, ok := New(t, Options{Seed: 7}).(*fixture)
	if !ok {
		t.Fatal("combattest: not a fixture")
	}
	me := f.Caster(CasterSpec{Class: class, Node: 1})
	maxHP, _ = f.ent(me).Stats.Get(attr.StatHPMax)
	if maxHP <= 0 || f.HP(me) != maxHP {
		t.Fatalf("%s: HP %d of %d at the start", class, f.HP(me), maxHP)
	}
	basic := api.SkillID(f.book.Basic(build.ClassID(f.ent(me).Profile.ClassID)))
	low = maxHP
	for i, wave := range tutorialWaves {
		var foxes []api.EntityID
		for _, at := range wave {
			foxes = append(foxes, f.Monster(monster, at))
		}
		start := f.Now()
		end := start + fightCapMs
		for f.anyAlive(foxes) {
			if f.Now() >= end {
				t.Fatalf("%s: wave %d not killed in %d ms", class, i+1, fightCapMs)
			}
			if hp := f.HP(me); hp <= 0 {
				t.Fatalf("%s: died in wave %d", class, i+1)
			}
			f.tryCast(me, basic, f.firstAlive(foxes))
			f.Advance(pollMs)
			low = min(low, f.HP(me))
		}
		t.Logf("%s: wave %d (%d foxes) cleared in %.1f s", class, i+1, len(wave), float64(f.Now()-start)/1000)
	}
	return low, maxHP
}

// anyAlive reports whether one of ids is still a living entity.
func (f *fixture) anyAlive(ids []api.EntityID) bool { return f.firstAlive(ids) != 0 }

// firstAlive is the first of ids still alive, or 0.
func (f *fixture) firstAlive(ids []api.EntityID) api.EntityID {
	for _, id := range ids {
		if e, ok := f.sc.Entities().Get(entity.ID(id)); ok && e.Alive && e.Combat.HP > 0 {
			return id
		}
	}
	return 0
}

// tryCast submits skill at target now, facing it; a refusal (a cast still
// running, recovery) is ignored, the next poll tries again.
func (f *fixture) tryCast(caster api.EntityID, skill api.SkillID, target api.EntityID) {
	f.tb.Helper()
	e, tgt := f.ent(caster), f.ent(target)
	d := tgt.Move.Pos()
	o := e.Move.Pos()
	deg := math.Atan2(float64(d.Y-o.Y), float64(d.X-o.X)) * 180 / math.Pi
	if deg < 0 {
		deg += 360
	}
	f.casts[caster]++
	in := &pb.SkillSubmit{CastSeq: f.casts[caster], SkillId: string(skill), TargetEntityId: uint64(target),
		Facing: &pb.Direction{AngleMdeg: uint32(math.Round(deg*1000)) % 360_000}}
	cmd := port.Command{Character: e.Character, Conn: e.Conn, Envelope: &pb.Envelope{RequestId: "combattest",
		Payload: &pb.Envelope_SkillSubmit{SkillSubmit: in}}}
	delete(f.replies, e.Conn)
	f.sc.Command(f.cur(), &cmd)
}

// tutorialFoxHPFP and normalMeleeHPFP are the HP coefficients (× the node
// attack anchor, 10000 = 1.0) the ISS-350 follow-up pins: the tutorial fox
// keeps the pre-ISS-350 3.2, ordinary m101 has the ×1.5 value 4.8.
const (
	tutorialFoxHPFP = 32000
	normalMeleeHPFP = 48000
)

// ISS-350 follow-up (controller 2026-12-26): the tutorial fox m101_tut
// goes back to its pre-ISS-350 HP at every node it is born at, while m101
// keeps the ×1.5 value.
func TestTutorialFoxKeepsPreISS350HP(t *testing.T) {
	f, ok := New(t, Options{Seed: 7}).(*fixture)
	if !ok {
		t.Fatal("combattest: not a fixture")
	}
	for _, c := range []struct {
		id string
		fp num.RatioFP
	}{{"m101_tut", tutorialFoxHPFP}, {"m101", normalMeleeHPFP}} {
		tpl := f.env.tpls[c.id]
		for n := tpl.Node; n <= tpl.NodeHi; n++ {
			e, err := f.env.factory.Monster(tpl.At(n), pt(api.Vec2{}))
			if err != nil {
				t.Fatalf("%s node %d: %v", c.id, n, err)
			}
			want, err := c.fp.Apply(e.Attrs.Anchors().Attack, num.HalfUp)
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := e.Stats.Get(attr.StatHPMax); got != want {
				t.Errorf("%s node %d: HP %d, want %d", c.id, n, got, want)
			}
		}
	}
}
