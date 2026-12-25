package combattest

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/affix"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// P2-S07d (ISS-332①): the echo's extra hit and the rift's death area each
// send a read-only ground warning to the players before they land; the
// warning lasts the configured time (echo warning_ms, rift delay_ms) and
// the damage lands no earlier than lands_at.

// checkWarning asserts that every player connection got exactly one
// warning of reason, shape and source as configured, that lands −
// starts equals lead, that it arrived at its start, and that every hit
// of area id landed at or after lands_at. It returns the warning.
func (f *fixture) checkWarning(t *testing.T, id string, reason pb.GroundWarningReason, src entity.ID, m affix.Modifier,
	players ...api.EntityID) *pb.GroundWarning {
	t.Helper()
	if len(f.warnings) != len(players) {
		t.Fatalf("%d warnings sent, want one per player (%d)", len(f.warnings), len(players))
	}
	got := map[string]bool{}
	w := f.warnings[0].W
	for _, x := range f.warnings {
		got[string(x.Conn)] = true
		if x.W != w && x.W.GetWarningId() != w.GetWarningId() {
			t.Errorf("players got different warnings: %v vs %v", x.W, w)
		}
		if int64(x.At) != x.W.GetStartsAtUnixMs() {
			t.Errorf("warning arrived at %d, starts at %d", x.At, x.W.GetStartsAtUnixMs())
		}
	}
	for _, p := range players {
		if !got[string(f.ent(p).Conn)] {
			t.Errorf("player %d got no warning", p)
		}
	}
	if w.GetReason() != reason || w.GetSourceEntityId() != uint64(src) || w.GetWarningId() == 0 {
		t.Errorf("warning %v, want reason %v from %d", w, reason, src)
	}
	if lead := w.GetLandsAtUnixMs() - w.GetStartsAtUnixMs(); lead != int64(m.Delay) {
		t.Errorf("lands − starts = %d ms, want the configured %d", lead, m.Delay)
	}
	sh := w.GetShape()
	if sh.GetKind() != pb.ShapeKind_SHAPE_KIND_CIRCLE || sh.GetRadiusMm() != uint32(m.Radius) || sh.GetCueId() != m.Telegraph {
		t.Errorf("warning shape %v, want a circle of %d mm, cue %s", sh, m.Radius, m.Telegraph)
	}
	hits := f.areaHits(id)
	if len(hits) == 0 {
		t.Fatalf("%s never landed", id)
	}
	for _, h := range hits {
		if int64(h.At) < w.GetLandsAtUnixMs() {
			t.Errorf("%s landed at %d, before lands_at %d", id, h.At, w.GetLandsAtUnixMs())
		}
	}
	return w
}

func TestEchoWarnsBeforeLanding(t *testing.T) {
	f := New(t, Options{Seed: 1}).(*fixture)
	echo := f.affix("echo")
	m, _ := echo.Mod(affix.NthBasicHit)
	mob := f.quiet("m106", api.Vec2{}, echo)
	a := f.Caster(CasterSpec{At: api.Vec2{X: 1500}})
	b := f.Caster(CasterSpec{At: api.Vec2{X: -1000, Y: 1000}})
	for i := range 3 {
		f.monsterCast(mob, "n01_bite_m106", a)
		f.Advance(2000)
		if i < 2 && len(f.warnings) != 0 {
			t.Fatalf("a warning after basic attack %d", i+1)
		}
	}
	w := f.checkWarning(t, "affix:echo", pb.GroundWarningReason_GROUND_WARNING_REASON_AFFIX_ECHO, mob.ID, m, a, b)
	if o := w.GetShape().GetOrigin(); o.GetXMm() != 0 || o.GetYMm() != 0 {
		t.Errorf("echo warning at %v, want the monster's spot", o)
	}
}

func TestRiftWarnsBeforeLanding(t *testing.T) {
	f := New(t, Options{Seed: 1}).(*fixture)
	rift := f.affix("rift")
	m, _ := rift.Mod(affix.OnDeathArea)
	mob := f.quiet("m106", api.Vec2{X: 500}, rift)
	a := f.Caster(CasterSpec{At: api.Vec2{X: 2000}})
	mob.Combat.HP = 1
	f.Cast(a, f.ent(a).Skills.Basic, Aim{Target: api.EntityID(mob.ID)})
	var died num.Millis
	for range 40 {
		f.Advance(50)
		if _, ok := f.sc.Entities().Get(mob.ID); !ok && died == 0 {
			died = f.Now()
		}
	}
	w := f.checkWarning(t, "affix:rift", pb.GroundWarningReason_GROUND_WARNING_REASON_AFFIX_RIFT, mob.ID, m, a)
	if o := w.GetShape().GetOrigin(); o.GetXMm() != 500 || o.GetYMm() != 0 {
		t.Errorf("rift warning at %v, want the corpse", o)
	}
	if w.GetStartsAtUnixMs() != int64(died) {
		t.Errorf("rift warning starts at %d, want the death tick %d", w.GetStartsAtUnixMs(), died)
	}
}
