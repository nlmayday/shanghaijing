package cast_test

import (
	"slices"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

const t0 = num.Millis(1_000_000)

var debugOn = cast.Config{DebugUnlock: true}

func target(seq uint32, id build.SkillID) cast.Request {
	return cast.Request{Seq: seq, Skill: id, Target: dummyID}
}

// Idle → windup → commit → recovery → idle at windup_ms, commit_at_ms and
// recovery_ms of the contract.
func TestCastPhasesFollowContract(t *testing.T) {
	bk := book(t).WithEntry("qmj_s1", func(e *cast.Entry) { e.Contract.Recovery = 300 })
	m := cast.New(bk, debugOn)
	w, c, _ := rig(t, 3, "qmj_s1")
	en, _ := bk.Entry("qmj_s1")
	k := en.Contract
	if code := m.Submit(w, c, target(1, "qmj_s1"), t0); code != 0 {
		t.Fatalf("submit: %v", code)
	}
	if !c.Cast.Active || c.Cast.State.Phase != skill.PhaseWindup || c.Action != entity.ActionCasting {
		t.Fatalf("after submit: %+v action %d", c.Cast, c.Action)
	}
	if o := m.Step(w, c, t0+k.CommitAt-1); o.Commit || o.End || c.Cast.State.Phase != skill.PhaseWindup {
		t.Fatalf("before commit: %+v", o)
	}
	o := m.Step(w, c, t0+k.CommitAt)
	if !o.Commit || o.End || c.Cast.State.Phase != skill.PhaseRecovery {
		t.Fatalf("at commit %d: %+v phase %s", k.CommitAt, o, c.Cast.State.Phase)
	}
	if o := m.Step(w, c, t0+k.CommitAt+k.Recovery-1); o.End {
		t.Fatalf("recovery ended early: %+v", o)
	}
	o = m.Step(w, c, t0+k.CommitAt+k.Recovery)
	if !o.End || o.Result != pb.CastOutcome_CAST_OUTCOME_COMMITTED || c.Cast.Active || c.Action != entity.ActionFree {
		t.Fatalf("at end: %+v active %v action %d", o, c.Cast.Active, c.Action)
	}
	if k.Windup != 650 || k.CommitAt != 650 {
		t.Errorf("qmj_s1 windup %d commit %d, config says 650/650", k.Windup, k.CommitAt)
	}
}

// Every rejection has its own code and spends nothing.
func TestSubmitRejections(t *testing.T) {
	bk := book(t)
	cases := []struct {
		name string
		prep func(w *world, c, d *entity.Entity)
		req  cast.Request
		want pb.ErrorCode
	}{
		{"unknown", nil, target(1, "nope"), pb.ErrorCode_ERROR_CODE_SKILL_UNKNOWN},
		{"other class", nil, target(1, "zyw_a1"), pb.ErrorCode_ERROR_CODE_SKILL_NOT_UNLOCKED},
		{"not equipped", nil, cast.Request{Seq: 1, Skill: "qmj_a1", Facing: 0, HasFacing: true}, pb.ErrorCode_ERROR_CODE_SKILL_NOT_EQUIPPED},
		{"resource", func(_ *world, c, _ *entity.Entity) { c.Combat.MP = 9 }, target(1, "qmj_s1"), pb.ErrorCode_ERROR_CODE_SKILL_INSUFFICIENT_RESOURCE},
		{"cooldown", func(_ *world, c, _ *entity.Entity) {
			c.Combat.SetCooldown(entity.Cooldown{Skill: "qmj_s1", ReadyAt: t0 + 1, Total: 16000})
		}, target(1, "qmj_s1"), pb.ErrorCode_ERROR_CODE_SKILL_ON_COOLDOWN},
		{"range", func(_ *world, _, d *entity.Entity) { d.Move.Place(geom.Pt{X: 12_201, Y: 10_000}) }, target(1, "qmj_a0"), pb.ErrorCode_ERROR_CODE_SKILL_OUT_OF_RANGE},
		{"dead target", func(_ *world, _, d *entity.Entity) { d.Alive = false }, target(1, "qmj_a0"), pb.ErrorCode_ERROR_CODE_SKILL_INVALID_TARGET},
		{"no target", nil, cast.Request{Seq: 1, Skill: "qmj_a0"}, pb.ErrorCode_ERROR_CODE_SKILL_INVALID_TARGET},
		{"self target", nil, cast.Request{Seq: 1, Skill: "qmj_a0", Target: casterID}, pb.ErrorCode_ERROR_CODE_SKILL_INVALID_TARGET},
		{"action locked", func(_ *world, c, _ *entity.Entity) { c.Action = entity.ActionLocked }, target(1, "qmj_s1"), pb.ErrorCode_ERROR_CODE_SKILL_ACTION_LOCKED},
		{"dead caster", func(_ *world, c, _ *entity.Entity) { c.Alive = false }, target(1, "qmj_s1"), pb.ErrorCode_ERROR_CODE_WORLD_ENTITY_DEAD},
		{"stale seq", func(_ *world, c, _ *entity.Entity) { c.CastSeq = 1 }, target(1, "qmj_s1"), pb.ErrorCode_ERROR_CODE_PROTOCOL_VIOLATION},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := cast.New(bk, debugOn)
			w, c, d := rig(t, 3, "qmj_s1")
			if tc.prep != nil {
				tc.prep(w, c, d)
			}
			mp, cds := c.Combat.MP, slices.Clone(c.Combat.Cooldowns)
			if got := m.Submit(w, c, tc.req, t0); got != tc.want {
				t.Fatalf("code %v, want %v", got, tc.want)
			}
			if c.Cast.Active || c.Combat.MP != mp || !slices.Equal(c.Combat.Cooldowns, cds) {
				t.Errorf("rejection changed state: cast %v mp %d cooldowns %v", c.Cast.Active, c.Combat.MP, c.Combat.Cooldowns)
			}
		})
	}
}

// The cooldown end is recorded at the commit point; the final cooldown and
// the basic interval never go below their floors (TC-CAP-003/004 inputs).
func TestCooldownAtCommitWithFloorsTCCAP003TCCAP004(t *testing.T) {
	bk := book(t)
	p := bk.Skill()
	m := cast.New(bk, debugOn)
	w, c, _ := rig(t, 3, "qmj_s1")
	set(c, attr.StatCooldownReduction, 9000)
	set(c, attr.StatAttackSpeed, 1_000_000)
	if code := m.Submit(w, c, target(1, "qmj_s1"), t0); code != 0 {
		t.Fatal(code)
	}
	if _, ok := c.Combat.CooldownOf("qmj_s1"); ok {
		t.Fatal("cooldown started before the commit point")
	}
	en, _ := bk.Entry("qmj_s1")
	at := t0 + en.Contract.CommitAt
	m.Step(w, c, at)
	cd, ok := c.Combat.CooldownOf("qmj_s1")
	want := skill.CooldownEnd(p, en.Contract, 9000, at)
	if !ok || cd.ReadyAt != want || cd.Total != want-at {
		t.Fatalf("cooldown %+v, want end %d", cd, want)
	}
	if cd.Total < p.MinCooldown || cd.Total < en.Contract.MinCooldown {
		t.Errorf("final cooldown %d below floor %d", cd.Total, p.MinCooldown)
	}
	if c.Combat.MP != 90-en.Contract.Cost {
		t.Errorf("mp %d after commit, want %d", c.Combat.MP, 90-en.Contract.Cost)
	}
	// Basic attack: interval floor.
	if code := m.Submit(w, c, target(2, "qmj_a0"), at+50); code != 0 {
		t.Fatal(code)
	}
	b, _ := bk.Entry("qmj_a0")
	gap := c.BasicReady - (at + 50)
	if gap != skill.BasicInterval(p, b.Contract.Cooldown, 1_000_000, 0) || gap < p.BasicIntervalFloor {
		t.Errorf("basic interval %d, floor %d", gap, p.BasicIntervalFloor)
	}
	end := at + 50 + b.Contract.CommitAt + b.Contract.Recovery // the basic attack's windup and recovery (DEC-2026-148②)
	m.Step(w, c, end)
	if c.Cast.Active || end >= c.BasicReady {
		t.Fatalf("basic attack still casting at %d or interval %d not longer than its cast", end, gap)
	}
	if code := m.Submit(w, c, target(3, "qmj_a0"), end); code != pb.ErrorCode_ERROR_CODE_SKILL_ON_COOLDOWN {
		t.Errorf("basic attack inside its interval: %v", code)
	}
}

// Cancel during the windup follows cancel_rule; after the commit point it
// is refused.
func TestCancel(t *testing.T) {
	bk := book(t)
	m := cast.New(bk, debugOn)
	w, c, _ := rig(t, 3, "qmj_s1")
	_ = m.Submit(w, c, target(4, "qmj_s1"), t0)
	if _, code := m.Cancel(c, 3, t0+10); code != pb.ErrorCode_ERROR_CODE_SKILL_NOT_CANCELLABLE {
		t.Errorf("cancel of another seq: %v", code)
	}
	o, code := m.Cancel(c, 4, t0+100)
	if code != 0 || !o.End || o.Result != pb.CastOutcome_CAST_OUTCOME_CANCELLED || c.Cast.Active || c.Action != entity.ActionFree {
		t.Fatalf("cancel in windup: %+v %v", o, code)
	}
	if _, ok := c.Combat.CooldownOf("qmj_s1"); ok || c.Combat.MP != 90 {
		t.Errorf("cancel spent: mp %d cooldowns %v", c.Combat.MP, c.Combat.Cooldowns)
	}
	// After the commit point (with a recovery to still be casting).
	bk2 := bk.WithEntry("qmj_s1", func(e *cast.Entry) { e.Contract.Recovery = 300 })
	m2 := cast.New(bk2, debugOn)
	w, c, _ = rig(t, 3, "qmj_s1")
	_ = m2.Submit(w, c, target(5, "qmj_s1"), t0)
	m2.Step(w, c, t0+650)
	if _, code := m2.Cancel(c, 5, t0+700); code != pb.ErrorCode_ERROR_CODE_SKILL_NOT_CANCELLABLE {
		t.Errorf("cancel after commit: %v", code)
	}
	// cancel_rule NONE.
	m3 := cast.New(bk.WithEntry("qmj_s1", func(e *cast.Entry) { e.Cancel = cast.CancelNever }), debugOn)
	w, c, _ = rig(t, 3, "qmj_s1")
	_ = m3.Submit(w, c, target(6, "qmj_s1"), t0)
	if _, code := m3.Cancel(c, 6, t0+10); code != pb.ErrorCode_ERROR_CODE_SKILL_NOT_CANCELLABLE {
		t.Errorf("cancel_rule NONE: %v", code)
	}
}

// A skill with no cast_stability falls back to the caster's category
// default (05 §7.0): 1 for players, 2 (default_cast_stability.boss) for a
// boss-rank monster, so interrupt power 1 breaks a player's windup but not
// a boss's, and power 2 still breaks the boss's (总指挥 2026-12-26).
func TestInterruptDefaultStabilityFollowsCasterCategory(t *testing.T) {
	bk := book(t).WithEntry("qmj_s1", func(e *cast.Entry) { e.Contract.CastStability = 0 })
	ctl := bk.Combat().Control
	if ctl.PlayerCastStability != 1 || ctl.BossCastStability != 2 {
		t.Fatalf("defaults player %d boss %d, test assumes 1 and 2", ctl.PlayerCastStability, ctl.BossCastStability)
	}
	cases := []struct {
		rank      string
		power     int
		interrupt bool
	}{
		{"", 1, true},
		{"ELITE", 1, true},
		{"CAVE_BOSS", 1, false},
		{"REGION_BOSS", 1, false},
		{"TEAM_BOSS", 1, false},
		{"REGION_BOSS", 2, true},
	}
	for _, tc := range cases {
		m := cast.New(bk, debugOn)
		w, c, _ := rig(t, 3, "qmj_s1")
		c.Profile.Rank = tc.rank
		if code := m.Submit(w, c, target(1, "qmj_s1"), t0); code != 0 {
			t.Fatalf("%q submit: %v", tc.rank, code)
		}
		o, err := m.Interrupt(c, tc.power, t0+100)
		if err != nil {
			t.Fatalf("%q power %d: %v", tc.rank, tc.power, err)
		}
		if o.End != tc.interrupt {
			t.Errorf("rank %q power %d: interrupted %v, want %v", tc.rank, tc.power, o.End, tc.interrupt)
		}
	}
}

// An interruptible windup hit by a strong enough interrupt does not
// resolve, costs half its mana and enters half its cooldown; only the
// first interrupt of a cast counts.
func TestInterrupt(t *testing.T) {
	bk := book(t)
	ctl := bk.Combat().Control
	m := cast.New(bk, debugOn)
	w, c, _ := rig(t, 3, "qmj_s1")
	_ = m.Submit(w, c, target(1, "qmj_s1"), t0)
	if o, err := m.Interrupt(c, ctl.PlayerCastStability-1, t0+100); err != nil || o.End {
		t.Fatalf("weak interrupt: %+v %v", o, err)
	}
	o, err := m.Interrupt(c, 2, t0+200)
	if err != nil || !o.End || o.Result != pb.CastOutcome_CAST_OUTCOME_INTERRUPTED || o.Reason != combat.ReasonInterruptPower {
		t.Fatalf("interrupt: %+v %v", o, err)
	}
	en, _ := bk.Entry("qmj_s1")
	mpCost, _ := ctl.OnInterruptMPCost.Apply(en.Contract.Cost, num.Floor)
	cdLen, _ := ctl.OnInterruptCooldown.Apply(int64(en.Contract.Cooldown), num.Floor)
	cd, _ := c.Combat.CooldownOf("qmj_s1")
	if c.Combat.MP != 90-mpCost || cd.ReadyAt != t0+200+num.Millis(cdLen) {
		t.Errorf("after interrupt mp %d (cost %d), cooldown %+v (len %d)", c.Combat.MP, mpCost, cd, cdLen)
	}
	if o, _ := m.Interrupt(c, 2, t0+200); o.End || c.Combat.MP != 90-mpCost {
		t.Errorf("second interrupt counted: %+v mp %d", o, c.Combat.MP)
	}
	if o := m.Step(w, c, t0+650); o.Commit {
		t.Error("interrupted cast committed")
	}
}

// Windups under 0.6 s are not interruptible by default; 断岳 (qmj_s1) and
// 青冥剑阵 (qmj_q2) are.
func TestDefaultInterruptible(t *testing.T) {
	bk := book(t)
	for _, id := range []build.SkillID{"qmj_a0", "qmj_a1", "qmj_a2", "qmj_a3", "qmj_s1", "qmj_s2", "qmj_q1", "qmj_q2"} {
		en, ok := bk.Entry(id)
		if !ok {
			t.Fatalf("no %s", id)
		}
		k := en.Contract
		def := combat.DefaultInterruptible(bk.Combat(), k.Windup, en.Basic, false)
		if k.Interruptible != def {
			t.Errorf("%s: interruptible %v, §7.0 default %v (windup %d)", id, k.Interruptible, def, k.Windup)
		}
	}
	for _, id := range []build.SkillID{"qmj_s1", "qmj_q2"} {
		if en, _ := bk.Entry(id); !en.Contract.Interruptible {
			t.Errorf("%s not interruptible", id)
		}
	}
	m := cast.New(bk, debugOn)
	w, c, _ := rig(t, 1, "qmj_a1")
	_ = m.Submit(w, c, cast.Request{Seq: 1, Skill: "qmj_a1", HasFacing: true}, t0)
	if o, _ := m.Interrupt(c, 2, t0+50); o.End {
		t.Errorf("qmj_a1 (250 ms windup) interrupted: %+v", o)
	}
}

// One active skill per entity at a time.
func TestOneCastAtATime(t *testing.T) {
	m := cast.New(book(t), debugOn)
	w, c, _ := rig(t, 3, "qmj_s1", "qmj_a1")
	if code := m.Submit(w, c, target(1, "qmj_s1"), t0); code != 0 {
		t.Fatal(code)
	}
	if code := m.Submit(w, c, cast.Request{Seq: 2, Skill: "qmj_a1", HasFacing: true}, t0+50); code != pb.ErrorCode_ERROR_CODE_SKILL_ACTION_LOCKED {
		t.Errorf("second cast during windup: %v", code)
	}
	if code := m.Submit(w, c, target(3, "qmj_a0"), t0+50); code != pb.ErrorCode_ERROR_CODE_SKILL_ACTION_LOCKED {
		t.Errorf("basic attack during windup: %v", code)
	}
}

// The mechanics' required resources gate the cast (timeline.Mechanics).
func TestRequiredResource(t *testing.T) {
	bk := book(t)
	var skillID build.SkillID
	mech := bk.Mechanics("qmj_sha", 5)
	for _, r := range mech.Resources {
		for _, cr := range r.Consumes {
			if cr.Require {
				skillID = cr.Skill
			}
		}
	}
	if skillID == "" {
		t.Skip("qmj_sha has no required resource")
	}
	m := cast.New(bk, debugOn)
	w, c, _ := rig(t, 5, skillID)
	req := target(1, skillID)
	req.HasFacing, req.HasPoint, req.Point = true, true, geom.Pt{X: 12_000, Y: 10_000}
	if code := m.Submit(w, c, req, t0); code != pb.ErrorCode_ERROR_CODE_SKILL_CONDITION_UNMET {
		t.Errorf("%s without its resource: %v", skillID, code)
	}
	w.stacks = 10
	req.Seq = 2
	if code := m.Submit(w, c, req, t0); code != 0 {
		t.Errorf("%s with its resource: %v", skillID, code)
	}
}
