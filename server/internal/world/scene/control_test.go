package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/death"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

// P2-A02 控制、递减、霸体、击退与打断（02_requirements/05 §7.0、§7.0.1、§7.1、
// §10.2 控制抗性）。Every test lands its controls through Scene.ApplyEffect,
// the kernel path a skill's target effects and Context.ApplyEffect take.

func ccRow(id, status string, dur int64) map[string]any {
	r := map[string]any{"id": id, "effect_id": id, "effect_kind": "TAG", "can_crit": false, "status_id": status}
	if dur > 0 {
		r["duration_ms"] = dur
	}
	return r
}

var ccRows = []map[string]any{
	ccRow("t_stun", "stun", 1200), ccRow("t_daze", "daze", 1200), ccRow("t_knockup", "knockup", 1200),
	ccRow("t_fear", "fear", 1200), ccRow("t_root", "root", 1200), ccRow("t_knock", "knockback", 0),
	ccRow("t_sa", "super_armor", 60_000), ccRow("t_stun_short", "stun", 120),
	ccRow("t_silence", "silence", 1200), ccRow("t_disarm", "disarm", 1200),
	{"id": "t_slow", "effect_id": "t_slow", "effect_kind": "TAG", "can_crit": false, "status_id": "slow", "duration_ms": int64(1200),
		"stat_id": "MOVE_SPEED_BONUS", "flat_value": int64(-3000)},
	{"id": "t_dot", "effect_id": "t_dot", "effect_kind": "DAMAGE", "can_crit": false, "status_id": "poison_dot",
		"duration_ms": int64(3000), "tick_interval_ms": int64(100), "coefficient_fp": int64(1000)},
}

// ccRig is a cast rig on terr whose book has the control test rows; the
// player (the controlled one in most tests) stands at (start, start), the
// dummy 2 m east.
func ccRig(t testing.TB, terr move.Terrain) *castRig {
	t.Helper()
	_, b, kit := combatKit(t)
	src := overlaySource{Source: formalCombat.snap, effects: ccRows}
	bk, err := cast.NewBook(src, b, kit)
	if err != nil {
		t.Fatal(err)
	}
	res, err := resolve.New(resolve.Config{Combat: b.Combat.Params, Attr: b.Attr.Params})
	if err != nil {
		t.Fatal(err)
	}
	rules := testSession
	cfg := scene.Config{MapID: "w01", Skills: cast.New(bk, cast.Config{}), Resolver: res, Session: &rules, Respawn: &death.Rules{Restore: 5000}}
	r := newCastRigOn(t, terr, cast.Config{}, cfg)
	for _, e := range []*entity.Entity{r.pl, r.dummy, r.peer} {
		setStat(e, attr.StatAtkMin, 100)
		setStat(e, attr.StatAtkMax, 100)
		e.Attrs.SetAnchors(attr.NodeAnchors{K: 100})
	}
	return r
}

// ccOf is e's instance of status (nil without one).
func ccOf(e *entity.Entity, status string) *entity.Effect {
	for i := range e.Combat.Effects {
		if e.Combat.Effects[i].Status == status {
			return &e.Combat.Effects[i]
		}
	}
	return nil
}

func ccDur(e *entity.Entity, status string) num.Millis {
	if x := ccOf(e, status); x != nil {
		return x.ExpiresAt - x.AppliedAt
	}
	return 0
}

// untilGone ticks until e no longer holds status.
func (r *castRig) untilGone(t testing.TB, e *entity.Entity, status string) {
	t.Helper()
	for range 400 {
		if ccOf(e, status) == nil {
			return
		}
		r.tick()
	}
	t.Fatalf("%s never ended", status)
}

// TC-CC-001 on the runtime path: 1.2 s hard control, 20% tenacity, four in a
// row: 0.96, 0.48, 0.24 s, then immune; the controlled player is locked for
// exactly that long.
func TestControlTCCC001Runtime(t *testing.T) {
	r := ccRig(t, flat{})
	setStat(r.pl, attr.StatTenacity, 2000)
	for i, want := range []num.Millis{960, 480, 240} {
		r.apply(t, r.dummy, r.pl, "t_stun")
		if got := ccDur(r.pl, "stun"); got != want {
			t.Fatalf("stun %d lasts %d ms, want %d", i+1, got, want)
		}
		if r.pl.Lock() != move.Locked || r.pl.MoveLocks()&entity.LockHardControl == 0 {
			t.Fatalf("stun %d: lock %v / %b", i+1, r.pl.Lock(), r.pl.MoveLocks())
		}
		start := r.at()
		r.untilGone(t, r.pl, "stun")
		if el := r.at() - start; el < want || el >= want+50 {
			t.Fatalf("stun %d ended after %d ms, want %d", i+1, el, want)
		}
		if r.pl.Lock() != move.Free {
			t.Fatalf("stun %d over, still locked", i+1)
		}
	}
	r.apply(t, r.dummy, r.pl, "t_stun")
	if ccOf(r.pl, "stun") != nil || r.pl.Lock() != move.Free {
		t.Fatal("fourth hard control landed, want immune")
	}
}

// The sequence resets the configured 8 s after the last hard control of the
// group ended (not before).
func TestControlDRResets(t *testing.T) {
	for _, tc := range []struct {
		wait int
		want num.Millis
	}{{183, 600}, {184, 1200}} { // 1.2 s stun + 8 s = 184 ticks of 50 ms
		r := ccRig(t, flat{})
		r.apply(t, r.dummy, r.pl, "t_stun")
		r.ticks(tc.wait)
		r.apply(t, r.dummy, r.pl, "t_stun")
		if got := ccDur(r.pl, "stun"); got != tc.want {
			t.Fatalf("after %d ticks the stun lasts %d, want %d", tc.wait, got, tc.want)
		}
	}
}

// Hard control and root diminish separately; daze counts as hard control.
func TestControlGroupsIndependent(t *testing.T) {
	r := ccRig(t, flat{})
	steps := []struct {
		effect, status string
		want           num.Millis
	}{
		{"t_stun", "stun", 1200}, {"t_root", "root", 1200}, {"t_daze", "daze", 600}, {"t_root", "root", 600},
		{"t_knockup", "knockup", 300}, {"t_fear", "fear", 0},
	}
	for _, s := range steps {
		r.apply(t, r.dummy, r.pl, s.effect)
		if got := ccDur(r.pl, s.status); got != s.want {
			t.Fatalf("%s lasts %d, want %d", s.effect, got, s.want)
		}
		r.untilGone(t, r.pl, s.status)
	}
}

// Super armour: immune to hard control and knockback, not to root, slow or
// damage; a hard control on a super-armoured caster does not land but still
// interrupts its interruptible windup (§7.0 打断与控制分别结算).
func TestControlSuperArmor(t *testing.T) {
	r := ccRig(t, flat{})
	r.apply(t, r.pl, r.pl, "t_sa")
	from := r.pl.Move.Pos()
	r.apply(t, r.dummy, r.pl, "t_stun")
	r.apply(t, r.dummy, r.pl, "t_knock")
	if ccOf(r.pl, "stun") != nil || r.pl.Move.Pos() != from || r.pl.Lock() != move.Free {
		t.Fatalf("super armour let hard control or knockback through: pos %v, effects %+v", r.pl.Move.Pos(), r.pl.Combat.Effects)
	}
	r.apply(t, r.dummy, r.pl, "t_root")
	r.apply(t, r.dummy, r.pl, "t_slow")
	if ccOf(r.pl, "root") == nil || ccOf(r.pl, "slow") == nil || r.pl.Lock() != move.Locked {
		t.Fatalf("super armour blocked root or slow: %+v", r.pl.Combat.Effects)
	}
	hp := r.pl.Combat.HP
	r.sc.DamageForTest(r.now(), r.dummy, r.pl, 10)
	if r.pl.Combat.HP != hp-10 {
		t.Fatal("super armour blocked damage")
	}

	r = ccRig(t, flat{})
	r.apply(t, r.pl, r.pl, "t_sa")
	r.tick(r.submit("qmj_s1", r.dummy.ID)) // 650 ms interruptible windup
	if !r.pl.Cast.Active {
		t.Fatal("no cast")
	}
	r.apply(t, r.dummy, r.pl, "t_stun")
	if r.pl.Cast.Active || ccOf(r.pl, "stun") != nil {
		t.Fatalf("super armour: cast active %v, stun %+v; want interrupted, no stun", r.pl.Cast.Active, ccOf(r.pl, "stun"))
	}
}

// Knockback: the default 1.5 m away from the source, never through terrain
// (stops at the wall), once per target per 2 s, outside the hard control
// diminishing returns.
func TestControlKnockback(t *testing.T) {
	r := ccRig(t, flat{})
	r.sc.Place(r.dummy, geom.Pt{X: start - 1000, Y: start})
	r.apply(t, r.dummy, r.pl, "t_knock")
	if p := r.pl.Move.Pos(); p != (geom.Pt{X: start + 1500, Y: start}) {
		t.Fatalf("knocked to %v, want 1.5 m east", p)
	}
	var corr *pb.PositionCorrection
	r.tick()
	for _, u := range updates(r.fr.takeFor("c9")) {
		if u.Correction != nil {
			corr = u.Correction
		}
	}
	if corr == nil || corr.Reason != pb.CorrectionReason_CORRECTION_REASON_DISPLACEMENT || corr.GetPosition().GetXMm() != start+1500 {
		t.Fatalf("knocked player's correction %v", corr)
	}
	at := r.pl.Move.Pos()
	r.apply(t, r.dummy, r.pl, "t_knock")
	if r.pl.Move.Pos() != at {
		t.Fatal("second knockback within 2 s moved the target")
	}
	r.apply(t, r.dummy, r.pl, "t_stun")
	if got := ccDur(r.pl, "stun"); got != 1200 {
		t.Fatalf("stun after knockbacks lasts %d, want 1200 (knockback is not in the DR)", got)
	}
	r.untilGone(t, r.pl, "stun")
	r.ticks(40) // 2 s since the first knockback
	r.apply(t, r.dummy, r.pl, "t_knock")
	if r.pl.Move.Pos() == at {
		t.Fatal("knockback after 2 s did not move the target")
	}

	w := ccRig(t, wallAt{x: start + 1000})
	w.sc.Place(w.dummy, geom.Pt{X: start - 1000, Y: start})
	w.apply(t, w.dummy, w.pl, "t_knock")
	if p := w.pl.Move.Pos(); p.X <= start || p.X >= start+1000 || p.Y != start {
		t.Fatalf("knocked through the wall to %v", p)
	}
}

// Interrupt sources: hard control and knockback break an interruptible
// windup; plain damage, damage over time, slow and root do not.
func TestControlInterruptSources(t *testing.T) {
	for _, tc := range []struct {
		name   string
		land   func(t *testing.T, r *castRig)
		breaks bool
	}{
		{"stun", func(t *testing.T, r *castRig) { r.apply(t, r.dummy, r.pl, "t_stun") }, true},
		{"knockback", func(t *testing.T, r *castRig) { r.apply(t, r.dummy, r.pl, "t_knock") }, true},
		{"damage", func(t *testing.T, r *castRig) { r.sc.DamageForTest(r.now(), r.dummy, r.pl, 10) }, false},
		{"dot", func(t *testing.T, r *castRig) { r.apply(t, r.dummy, r.pl, "t_dot"); r.ticks(4) }, false},
		{"slow", func(t *testing.T, r *castRig) { r.apply(t, r.dummy, r.pl, "t_slow") }, false},
		{"root", func(t *testing.T, r *castRig) { r.apply(t, r.dummy, r.pl, "t_root") }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := ccRig(t, flat{})
			hp := r.pl.Combat.HP
			r.tick(r.submit("qmj_s1", r.dummy.ID))
			tc.land(t, r)
			if tc.name == "dot" && r.pl.Combat.HP >= hp {
				t.Fatal("the damage over time never ticked")
			}
			if broke := !r.pl.Cast.Active; broke != tc.breaks {
				t.Fatalf("windup broken %v, want %v", broke, tc.breaks)
			}
		})
	}
}

// Hard control: no moving, no casting. Root: no moving, casting allowed.
func TestControlActionLocks(t *testing.T) {
	r := ccRig(t, flat{})
	r.apply(t, r.dummy, r.pl, "t_stun")
	from := r.pl.Move.Pos()
	r.tick(&pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: dir(1, 0)}})
	r.ticks(3)
	if r.pl.Move.Pos() != from {
		t.Fatal("stunned player moved")
	}
	r.fr.take()
	r.tick(r.submit("qmj_s1", r.dummy.ID))
	if r.pl.Cast.Active {
		t.Fatal("stunned player cast")
	}
	r.untilGone(t, r.pl, "stun")

	r = ccRig(t, flat{})
	r.apply(t, r.dummy, r.pl, "t_root")
	from = r.pl.Move.Pos()
	r.tick(&pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: dir(1, 0)}})
	r.ticks(3)
	if r.pl.Move.Pos() != from {
		t.Fatal("rooted player moved")
	}
	r.tick(r.submit("qmj_s1", r.dummy.ID))
	if !r.pl.Cast.Active {
		t.Fatal("rooted player could not cast")
	}
}

// Behaviour limits (§7.0.1, no launch source): silence blocks skills,
// disarm the basic attack.
func TestControlBehaviourLimits(t *testing.T) {
	r := ccRig(t, flat{})
	r.apply(t, r.dummy, r.pl, "t_silence")
	r.tick(r.submit("qmj_s1", r.dummy.ID))
	if r.pl.Cast.Active {
		t.Fatal("silenced player cast a skill")
	}
	r = ccRig(t, flat{})
	r.apply(t, r.dummy, r.pl, "t_disarm")
	r.tick(r.submit("qmj_a0", r.dummy.ID))
	if r.pl.Cast.Active {
		t.Fatal("disarmed player made a basic attack")
	}
	r.tick(r.submit("qmj_s1", r.dummy.ID))
	if !r.pl.Cast.Active {
		t.Fatal("disarmed player could not cast a skill")
	}
}

// §10.2: a reduced control never drops below the configured 0.10 s.
func TestControlMinDuration(t *testing.T) {
	r := ccRig(t, flat{})
	setStat(r.pl, attr.StatTenacity, 6000)
	r.apply(t, r.dummy, r.pl, "t_stun_short") // 120 × 40% = 48 ms → 100
	if got := ccDur(r.pl, "stun"); got != 100 {
		t.Fatalf("short stun lasts %d, want the 100 ms floor", got)
	}
}

// BenchmarkControlLanding is one hard control landing on the runtime path
// (DR, container, locks, telemetry), the DR reset between landings.
func BenchmarkControlLanding(b *testing.B) {
	r := ccRig(b, flat{})
	b.ReportAllocs()
	for b.Loop() {
		r.n += 400 // 20 s later: past the stun and the DR reset
		r.apply(b, r.dummy, r.pl, "t_stun")
	}
}

// ISS-324① (总指挥 2026-12-25): a control the diminishing returns made
// immune, or a knockback inside the once-per-window, does not interrupt:
// immunity exists so a target cannot be locked out by chained controls.
// (Super armour still lets the interrupt through, §7.0.)
func TestControlBlockedByDRDoesNotInterrupt(t *testing.T) {
	r := ccRig(t, flat{})
	for i := 0; i < 3; i++ {
		r.apply(t, r.dummy, r.pl, "t_stun")
		r.untilGone(t, r.pl, "stun")
	}
	r.tick(r.submit("qmj_s1", r.dummy.ID))
	if !r.pl.Cast.Active {
		t.Fatal("no cast")
	}
	r.apply(t, r.dummy, r.pl, "t_stun")
	if ccOf(r.pl, "stun") != nil {
		t.Fatal("fourth hard control landed, want immune")
	}
	if !r.pl.Cast.Active {
		t.Fatal("a hard control the diminishing returns made immune interrupted the windup")
	}
}

func TestControlKnockbackInWindowDoesNotInterrupt(t *testing.T) {
	r := ccRig(t, flat{})
	r.sc.Place(r.dummy, geom.Pt{X: start - 1000, Y: start})
	r.apply(t, r.dummy, r.pl, "t_knock")
	p := r.pl.Move.Pos()
	r.sc.Place(r.dummy, geom.Pt{X: p.X - 1000, Y: p.Y}) // back in reach after the push
	r.tick(r.submit("qmj_s1", r.dummy.ID))
	if !r.pl.Cast.Active {
		t.Fatal("no cast")
	}
	r.apply(t, r.dummy, r.pl, "t_knock")
	if r.pl.Move.Pos() != p {
		t.Fatal("second knockback within 2 s moved the target")
	}
	if !r.pl.Cast.Active {
		t.Fatal("a knockback inside the 2 s window interrupted the windup")
	}
}
