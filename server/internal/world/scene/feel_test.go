package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

// testBuffer is the cast input buffer of the feel tests (WORLD-RUNTIME-V1
// cast_input_buffer_ms today).
const testBuffer num.Millis = 150

func newFeelRig(t *testing.T) *castRig {
	t.Helper()
	return newCastRig(t, cast.Config{}, scene.Config{MapID: "w01", InputBuffer: testBuffer})
}

func autoAttack(target entity.ID, on bool) *pb.Envelope {
	return &pb.Envelope{RequestId: "auto", Payload: &pb.Envelope_AutoAttack{AutoAttack: &pb.AutoAttack{TargetEntityId: uint64(target), On: on}}}
}

// basicStarts are the distinct basic attack casts of caster among the
// frames, as the times they started (tick times passed in order).
type castLog struct {
	roots map[uint64]num.Millis
	stops []*pb.AutoAttackStopped
	errs  []*pb.Envelope
}

func (r *castRig) runLogged(n int, l *castLog, caster entity.ID, skill string, cmds ...*pb.Envelope) {
	for i := range n {
		if i == 0 {
			r.tick(cmds...)
		} else {
			r.tick()
		}
		for _, env := range r.fr.take() {
			if env.GetError() != nil {
				l.errs = append(l.errs, env)
			}
			for _, e := range env.GetWorldTickUpdate().GetEvents() {
				if c := e.GetCastStarted(); c != nil && c.CasterEntityId == uint64(caster) && c.SkillId == skill {
					if _, ok := l.roots[c.RootEventId]; !ok {
						l.roots[c.RootEventId] = r.at()
					}
				}
				if s := e.GetAutoAttackStopped(); s != nil {
					l.stops = append(l.stops, s)
				}
			}
		}
	}
}

func newLog() *castLog { return &castLog{roots: map[uint64]num.Millis{}} }

// Auto attack strikes on the attack interval, the same gate a SkillSubmit
// basic attack uses: pressing the basic attack meanwhile adds no strike.
func TestAutoAttackStrikesOnTheInterval(t *testing.T) {
	r := newFeelRig(t)
	l := newLog()
	r.runLogged(1, l, r.pl.ID, "qmj_a0", autoAttack(r.dummy.ID, true))
	r.runLogged(10, l, r.pl.ID, "qmj_a0")
	r.runLogged(30, l, r.pl.ID, "qmj_a0", r.submit("qmj_a0", r.dummy.ID))
	// 41 ticks of 50 ms from the first: strikes every 800 ms (qmj
	// base_attack_interval_ms, no attack speed) at 0, 800 and 1600 ms.
	if len(l.roots) != 3 {
		t.Fatalf("%d basic attacks in 2 s, want 3 (every 800 ms): %v", len(l.roots), l.roots)
	}
	if len(l.stops) != 0 {
		t.Errorf("auto attack stopped: %v", l.stops)
	}
}

// Auto attack stops with its reason: cancel, switching targets, moving.
func TestAutoAttackStopReasons(t *testing.T) {
	r := newFeelRig(t)
	other, err := r.sc.Entities().Add(entity.Entity{Kind: entity.Monster, Template: "M101", Alive: true,
		Move: move.NewMover(geom.Pt{X: start, Y: start + 2000}, 0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	setStat(other, attr.StatHPMax, 1_000_000)
	other.Combat.HP = 1_000_000
	for _, c := range []struct {
		name string
		cmd  *pb.Envelope
		want pb.AutoAttackStopReason
		tgt  entity.ID
	}{
		{"cancel", autoAttack(0, false), pb.AutoAttackStopReason_AUTO_ATTACK_STOP_REASON_CANCELLED, r.dummy.ID},
		{"switch", autoAttack(other.ID, true), pb.AutoAttackStopReason_AUTO_ATTACK_STOP_REASON_TARGET_SWITCHED, r.dummy.ID},
		{"move", &pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: dir(uint32(r.n+100), 90_000)}},
			pb.AutoAttackStopReason_AUTO_ATTACK_STOP_REASON_MOVED, r.dummy.ID},
	} {
		r.tick(autoAttack(r.dummy.ID, true))
		r.ticks(3)
		r.fr.take()
		l := newLog()
		r.runLogged(1, l, r.pl.ID, "qmj_a0", c.cmd)
		if len(l.stops) != 1 || l.stops[0].Reason != c.want || l.stops[0].TargetEntityId != uint64(c.tgt) {
			t.Errorf("%s: stops %v, want %v on %d", c.name, l.stops, c.want, c.tgt)
		}
		r.tick(&pb.Envelope{Payload: &pb.Envelope_MoveStop{MoveStop: &pb.MoveStop{Seq: uint32(r.n + 200)}}})
		r.tick(autoAttack(0, false))
		r.ticks(10)
		r.fr.take()
	}
}

// The target dying stops auto attack with TARGET_DEAD.
func TestAutoAttackStopsWhenTheTargetDies(t *testing.T) {
	r, _ := newDamageRig(t)
	r.dummy.Combat.HP = 1
	l := newLog()
	r.runLogged(5, l, r.pl.ID, "qmj_a0", autoAttack(r.dummy.ID, true))
	if len(l.stops) != 1 || l.stops[0].Reason != pb.AutoAttackStopReason_AUTO_ATTACK_STOP_REASON_TARGET_DEAD {
		t.Fatalf("stops %v, want TARGET_DEAD", l.stops)
	}
	if r.pl.Auto.On {
		t.Error("auto attack still on after the target died")
	}
}

// Out of range auto attack pauses without chasing or stopping and goes on
// when the target is back in range.
func TestAutoAttackPausesOutOfRange(t *testing.T) {
	r := newFeelRig(t)
	r.sc.Place(r.dummy, geom.Pt{X: start + 6000, Y: start})
	l := newLog()
	r.runLogged(10, l, r.pl.ID, "qmj_a0", autoAttack(r.dummy.ID, true))
	if len(l.roots) != 0 || len(l.stops) != 0 || r.pl.Move.Pos() != (geom.Pt{X: start, Y: start}) {
		t.Fatalf("out of range: %d strikes, stops %v, at %v (no chase, no stop)", len(l.roots), l.stops, r.pl.Move.Pos())
	}
	r.sc.Place(r.dummy, geom.Pt{X: start + 2000, Y: start})
	r.runLogged(2, l, r.pl.ID, "qmj_a0")
	if len(l.roots) != 1 {
		t.Fatalf("back in range: %d strikes, want 1", len(l.roots))
	}
}

// Another skill pauses auto attack; it picks up again when that cast is
// over, and no basic attack starts meanwhile.
func TestAutoAttackResumesAfterASkill(t *testing.T) {
	r := newFeelRig(t)
	l := newLog()
	r.runLogged(4, l, r.pl.ID, "qmj_a0", autoAttack(r.dummy.ID, true))
	before := len(l.roots)
	r.runLogged(1, l, r.pl.ID, "qmj_a0", r.submit("qmj_s1", r.dummy.ID)) // 650 ms windup
	r.runLogged(12, l, r.pl.ID, "qmj_a0")
	if len(l.roots) != before {
		t.Fatalf("%d basic attacks during the skill's windup", len(l.roots)-before)
	}
	r.runLogged(3, l, r.pl.ID, "qmj_a0")
	if len(l.roots) != before+1 || !r.pl.Auto.On {
		t.Fatalf("after the skill: %d new basic attacks, auto %v; want it resumed", len(l.roots)-before, r.pl.Auto)
	}
}

// The swordsman's basic attack has a 100 ms windup and 150 ms recovery
// (DEC-2026-148②⑥). A move intent releases it: in the windup it is
// cancelled, in the recovery it ends early; the move is not refused by the
// cast lock. Other skills keep their move lock.
func TestMoveReleasesBasicAttack(t *testing.T) {
	r := newFeelRig(t)
	move := func() (*pb.SkillResolved, *pb.PositionCorrection) {
		r.tick(&pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: dir(uint32(r.n+1), 90_000)}})
		var res *pb.SkillResolved
		var corr *pb.PositionCorrection
		for _, u := range updates(r.fr.take()) {
			for _, e := range u.GetEvents() {
				if x := e.GetSkillResolved(); x != nil && x.CasterEntityId == uint64(r.pl.ID) {
					res = x
				}
			}
			if u.Correction != nil {
				corr = u.Correction
			}
		}
		return res, corr
	}
	stop := func() {
		r.tick(&pb.Envelope{Payload: &pb.Envelope_MoveStop{MoveStop: &pb.MoveStop{Seq: uint32(r.n + 1)}}})
	}
	r.tick(r.submit("qmj_a0", r.dummy.ID))
	cs, _ := castEventsOf(updates(r.fr.take()))
	if cs == nil || cs.WindupMs != 100 || cs.CommitAtMs != 100 || cs.RecoveryMs != 150 {
		t.Fatalf("basic attack timeline %v, want windup 100, commit 100, recovery 150", cs)
	}
	res, corr := move() // 50 ms in: windup
	if res == nil || res.Outcome != pb.CastOutcome_CAST_OUTCOME_CANCELLED || corr != nil || r.pl.Cast.Active {
		t.Fatalf("move in the windup: resolved %v, correction %v", res, corr)
	}
	stop()
	r.ticks(20)
	r.fr.take()
	r.tick(r.submit("qmj_a0", r.dummy.ID))
	r.ticks(3) // 150 ms: committed at 100, recovering until 250
	r.fr.take()
	res, corr = move()
	if res == nil || res.Outcome != pb.CastOutcome_CAST_OUTCOME_COMMITTED || corr != nil || r.pl.Cast.Active {
		t.Fatalf("move in the recovery: resolved %v, correction %v", res, corr)
	}
	stop()
	r.ticks(2)
	r.fr.take()
	r.tick(r.submit("qmj_s1", r.dummy.ID))
	r.fr.take()
	if res, corr = move(); res != nil || corr == nil || corr.Reason != pb.CorrectionReason_CORRECTION_REASON_ACTION_LOCKED {
		t.Fatalf("move during qmj_s1: resolved %v, correction %v (want the cast lock)", res, corr)
	}
}

// DEC-2026-150: a skill submitted during the basic attack's recovery starts
// at once and cuts the recovery short (the basic attack resolves as
// committed first); during the windup it still waits.
func TestSkillCutsBasicRecovery(t *testing.T) {
	r := newFeelRig(t)
	r.tick(r.submit("qmj_a0", r.dummy.ID))
	r.ticks(3) // committed at 100 ms, recovering until 250 ms
	r.fr.take()
	l := newLog()
	var res *pb.SkillResolved
	r.tick(r.submit("qmj_a1", r.dummy.ID))
	for _, u := range updates(r.fr.take()) {
		for _, e := range u.GetEvents() {
			if c := e.GetCastStarted(); c != nil && c.SkillId == "qmj_a1" {
				l.roots[c.RootEventId] = r.at()
			}
			if x := e.GetSkillResolved(); x != nil && x.SkillId == "qmj_a0" {
				res = x
			}
		}
	}
	if len(l.roots) != 1 || res == nil || res.Outcome != pb.CastOutcome_CAST_OUTCOME_COMMITTED {
		t.Fatalf("skill in the basic recovery: started %v, basic resolved %v", l.roots, res)
	}
}

// Turning auto attack on at an invalid target answers with the same code
// as a basic attack SkillSubmit.
func TestAutoAttackInvalidTarget(t *testing.T) {
	r := newFeelRig(t)
	l := newLog()
	r.runLogged(1, l, r.pl.ID, "qmj_a0", autoAttack(9999, true))
	if len(l.errs) != 1 || l.errs[0].GetError().Code != pb.ErrorCode_ERROR_CODE_SKILL_INVALID_TARGET || l.errs[0].RequestId != "auto" {
		t.Fatalf("replies %v", l.errs)
	}
	if r.pl.Auto.On {
		t.Error("auto attack on at an invalid target")
	}
}

// The input buffer: a submission arriving at most the buffer before the
// caster is ready is held and cast when ready, with no refusal; earlier
// ones are refused as before. Basic attacks and skills both buffer.
func TestInputBuffer(t *testing.T) {
	r := newFeelRig(t)
	l := newLog()
	r.runLogged(1, l, r.pl.ID, "qmj_s1", r.submit("qmj_s1", r.dummy.ID)) // ends 650 ms later
	r.runLogged(8, l, r.pl.ID, "qmj_s1")                                 // 200 ms left
	r.runLogged(1, l, r.pl.ID, "qmj_a1", r.submit("qmj_a1", r.dummy.ID))
	if len(l.errs) != 1 || l.errs[0].GetError().Code != pb.ErrorCode_ERROR_CODE_SKILL_ACTION_LOCKED {
		t.Fatalf("200 ms early: replies %v, want ACTION_LOCKED", l.errs)
	}
	l = newLog()
	r.runLogged(1, l, r.pl.ID, "qmj_a1", r.submit("qmj_a1", r.dummy.ID)) // 150 ms left: buffered
	r.runLogged(2, l, r.pl.ID, "qmj_a1")
	if len(l.errs) != 0 || len(l.roots) != 0 {
		t.Fatalf("buffered: replies %v, started %v before ready", l.errs, l.roots)
	}
	r.runLogged(1, l, r.pl.ID, "qmj_a1")
	if len(l.roots) != 1 {
		t.Fatalf("buffered skill did not start when ready: %v", l.roots)
	}
	// Basic attack: pressed 100 ms before the interval allows.
	r.ticks(20)
	r.fr.take()
	l = newLog()
	r.runLogged(1, l, r.pl.ID, "qmj_a0", r.submit("qmj_a0", r.dummy.ID))
	r.runLogged(13, l, r.pl.ID, "qmj_a0")                                // 800 ms interval
	r.runLogged(4, l, r.pl.ID, "qmj_a0", r.submit("qmj_a0", r.dummy.ID)) // 100 ms early
	if len(l.errs) != 0 || len(l.roots) != 2 {
		t.Fatalf("basic attack pressed early: replies %v, %d strikes, want 2 and no refusal", l.errs, len(l.roots))
	}
}

// The basic attack has a cooldown entry: its button gets CooldownSync with
// the attack interval, and its display carries the interval.
func TestBasicAttackCooldownEntry(t *testing.T) {
	r := newFeelRig(t)
	r.tick(r.submit("qmj_a0", r.dummy.ID))
	var cd *pb.CooldownEntry
	for _, u := range updates(r.fr.take()) {
		for _, e := range u.GetEvents() {
			for _, c := range e.GetCooldownSync().GetCooldowns() {
				if c.SkillId == "qmj_a0" {
					cd = c
				}
			}
		}
	}
	if cd == nil || cd.TotalMs != 800 || cd.ReadyAtUnixMs != int64(r.at())+800 {
		t.Fatalf("basic attack cooldown %v at %d", cd, r.at())
	}
	for _, d := range r.pl.SkillView.GetSkills() {
		if d.SkillId == "qmj_a0" && d.CooldownMs != 800 {
			t.Errorf("basic attack display cooldown %d, want the interval 800", d.CooldownMs)
		}
	}
}

// Every tick update carries the server time; CastStarted carries the
// absolute commit and recovery end.
func TestEventTimes(t *testing.T) {
	r := newFeelRig(t)
	r.tick(r.submit("qmj_s1", r.dummy.ID))
	ups := updates(r.fr.take())
	if len(ups) == 0 {
		t.Fatal("no updates")
	}
	for _, u := range ups {
		if u.ServerTimeUnixMs != int64(r.at()) {
			t.Errorf("server_time_unix_ms %d, want %d", u.ServerTimeUnixMs, r.at())
		}
	}
	cs, _ := castEventsOf(ups)
	if cs == nil || cs.CommitAtUnixMs != int64(r.at())+650 || cs.RecoveryEndUnixMs != int64(r.at())+650 {
		t.Fatalf("cast times %v at %d", cs, r.at())
	}
}

func castEventsOf(ups []*pb.WorldTickUpdate) (*pb.CastStarted, bool) {
	for _, u := range ups {
		for _, e := range u.GetEvents() {
			if c := e.GetCastStarted(); c != nil {
				return c, true
			}
		}
	}
	return nil, false
}

// DamageDealt carries the hit weight: heavy exactly for critical hits and
// skills tagged heavy in the skill table, light otherwise.
func TestDamageHitWeight(t *testing.T) {
	r, _ := newDamageRig(t)
	setStat(r.pl, attr.StatCritChance, 5000)
	var got []*pb.DamageDealt
	for range 40 {
		r.tick(r.submit("qmj_a0", r.dummy.ID))
		r.ticks(16) // the 800 ms attack interval
		got = append(got, damageEvents(r.fr.take())...)
	}
	crit, plain := 0, 0
	for _, d := range got {
		want := pb.HitWeight_HIT_WEIGHT_LIGHT
		if d.Critical {
			want, crit = pb.HitWeight_HIT_WEIGHT_HEAVY, crit+1
		} else {
			plain++
		}
		if d.HitWeight != want || d.SourceEntityId != uint64(r.pl.ID) {
			t.Fatalf("hit weight %v for critical %v from %d", d.HitWeight, d.Critical, d.SourceEntityId)
		}
	}
	if crit == 0 || plain == 0 {
		t.Fatalf("%d critical and %d plain hits: the sample needs both", crit, plain)
	}
	// 断岳 (qmj_s1) carries the heavy tag in the skill table.
	setStat(r.pl, attr.StatCritChance, 0)
	r.tick(r.submit("qmj_s1", r.dummy.ID))
	got = damageEvents(r.fr.take())
	for range 14 {
		r.tick()
		got = append(got, damageEvents(r.fr.take())...)
	}
	if len(got) == 0 {
		t.Fatal("qmj_s1 dealt no damage")
	}
	for _, d := range got {
		if d.SkillId == "qmj_s1" && d.HitWeight != pb.HitWeight_HIT_WEIGHT_HEAVY {
			t.Errorf("qmj_s1 hit weight %v, want HEAVY", d.HitWeight)
		}
	}
}
