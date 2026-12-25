package combat

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

func control(t *testing.T, p Params, st ControlState, id string, base, ten, at int64, armor bool) (ControlResult, ControlState) {
	t.Helper()
	r, next, err := ApplyControl(p, ControlInput{StatusID: id, Base: num.Millis(base), Tenacity: num.BPS(ten), At: num.Millis(at), SuperArmor: armor}, st)
	if err != nil {
		t.Fatalf("ApplyControl(%s): %v", id, err)
	}
	return r, next
}

// §7.1, TC-CC-001: 1.2 s stun with 20% tenacity, four times: 0.96, 0.48, 0.24,
// immune; 8 s after the last one ends the sequence resets.
func TestControlDRTCCC001(t *testing.T) {
	p := testParams(t)
	var st ControlState
	at := int64(0)
	for i, want := range []int64{960, 480, 240} {
		var r ControlResult
		r, st = control(t, p, st, "STUN", 1200, 2000, at, false)
		if !r.Applied || r.Duration != num.Millis(want) {
			t.Fatalf("stun %d: %+v, want %d ms", i+1, r, want)
		}
		at += want
	}
	r, st := control(t, p, st, "KNOCKUP", 1200, 2000, at, false)
	if r.Applied || !r.Immune || r.Reason != ReasonDRImmune {
		t.Fatalf("fourth hard control: %+v, want immune", r)
	}
	lastEnd := at // the third stun ended here
	r, _ = control(t, p, st, "STUN", 1200, 2000, lastEnd+7999, false)
	if r.Applied {
		t.Fatal("reset before 8 s")
	}
	r, _ = control(t, p, st, "STUN", 1200, 2000, lastEnd+8000, false)
	if !r.Applied || r.Duration != 960 {
		t.Fatalf("after 8 s: %+v, want 960", r)
	}
}

// §7.1: root has its own DR group; slows stack by taking the highest;
// §10.2 floor of 0.10 s on reduced controls.
func TestControlGroupsAndFloor(t *testing.T) {
	p := testParams(t)
	var st ControlState
	_, st = control(t, p, st, "STUN", 1000, 0, 0, false)
	_, st = control(t, p, st, "STUN", 1000, 0, 1000, false)
	r, st := control(t, p, st, "ROOT", 1000, 0, 1500, false)
	if r.Duration != 1000 {
		t.Fatalf("root after two stuns: %d, want 1000 (own group)", r.Duration)
	}
	r, _ = control(t, p, st, "SILENCE", 1000, 0, 1500, false)
	if r.Duration != 1000 {
		t.Fatalf("silence: %d, want 1000 (own group)", r.Duration)
	}
	r, _ = control(t, p, ControlState{}, "STUN", 200, 6000, 0, false)
	if r.Duration != 100 {
		t.Fatalf("floor: %d, want 100", r.Duration)
	}
	slows, err := StackStatus(p, nil, ActiveStatus{StatusID: "SLOW", Source: "a", Value: 3000, ExpiresAt: 5000})
	if err != nil {
		t.Fatal(err)
	}
	slows, _ = StackStatus(p, slows, ActiveStatus{StatusID: "SLOW", Source: "b", Value: 2000, ExpiresAt: 9000})
	slows, _ = StackStatus(p, slows, ActiveStatus{StatusID: "SLOW", Source: "c", Value: 4000, ExpiresAt: 2000})
	if len(slows) != 1 || slows[0].Value != 4000 {
		t.Fatalf("slow stack: %+v, want one slow of 4000", slows)
	}
}

// §7.0 and §7.1: super armor blocks hard control and knockback, not root,
// and the interrupt check still runs.
func TestSuperArmorBlocksHardControlButNotInterrupt(t *testing.T) {
	p := testParams(t)
	r, st := control(t, p, ControlState{}, "STUN", 1000, 0, 0, true)
	if r.Applied || r.Reason != ReasonSuperArmor || r.InterruptPower != 2 {
		t.Fatalf("stun on super armor: %+v", r)
	}
	if len(st.Groups) != 0 {
		t.Fatal("blocked control entered the DR sequence")
	}
	r, _ = control(t, p, st, "KNOCKBACK", 0, 0, 0, true)
	if r.Applied {
		t.Fatal("knockback applied through super armor")
	}
	r, _ = control(t, p, st, "ROOT", 1000, 0, 0, true)
	if !r.Applied {
		t.Fatal("root must apply through super armor")
	}
	ir, err := Interrupt(p, InterruptInput{Phase: PhaseWindup, Interruptible: true, Power: InterruptPowerOf(p, "STUN"), Cost: 10, BaseCooldown: 8000})
	if err != nil || !ir.Interrupted {
		t.Fatalf("interrupt under super armor: %+v %v", ir, err)
	}
}

// §7.0.1: knockback works once per target per 2 s and never enters hard DR.
func TestKnockbackWindow(t *testing.T) {
	p := testParams(t)
	r, st := control(t, p, ControlState{}, "KNOCKBACK", 0, 0, 0, false)
	if !r.Applied || r.Distance != 1500 {
		t.Fatalf("first knockback %+v", r)
	}
	if r, _ := control(t, p, st, "KNOCKBACK", 0, 0, 1999, false); r.Applied || r.Reason != ReasonKnockbackWindow {
		t.Fatalf("second within 2 s: %+v", r)
	}
	if r, _ := control(t, p, st, "KNOCKBACK", 0, 0, 2000, false); !r.Applied {
		t.Fatal("knockback after 2 s refused")
	}
	if len(st.Groups) != 0 {
		t.Fatal("knockback entered a DR group")
	}
}

// §7.0, TC-INT-001: 4.0 s charge, 8% threshold, max HP 1818: 145 damage does
// not interrupt, 146 does — no interrupt skill needed.
func TestInterruptDamageThresholdTCINT001(t *testing.T) {
	p := testParams(t)
	for _, c := range []struct {
		dmg  int64
		want bool
	}{{145, false}, {146, true}} {
		r, err := Interrupt(p, InterruptInput{Phase: PhaseWindup, Interruptible: true, Boss: true, DamagePct: 800, AccumulatedDamage: c.dmg, TargetMaxHP: 1818})
		if err != nil || r.Interrupted != c.want {
			t.Errorf("damage %d: %+v %v, want %v", c.dmg, r, err, c.want)
		}
		if c.want && r.Reason != ReasonDamageThreshold {
			t.Errorf("reason %q", r.Reason)
		}
	}
}

// §7.0 defaults: player skills with windup ≥ 0.6 s are interruptible; shorter
// skills, basic attacks and "not interrupted by hits" skills are not.
func TestDefaultInterruptible(t *testing.T) {
	p := testParams(t)
	cases := []struct {
		windup        int64
		basic, noFlag bool
		want          bool
	}{{600, false, false, true}, {599, false, false, false}, {1200, true, false, false}, {1200, false, true, false}}
	for _, c := range cases {
		if got := DefaultInterruptible(p, num.Millis(c.windup), c.basic, c.noFlag); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}

// §7.0: a successful interrupt costs half the mana and half the base cooldown
// by default; a skill may declare its own ratios; the second interrupt event
// of the same cast costs nothing; committed casts cannot be interrupted;
// boss stability 2 needs power 2; immune casts never break.
func TestInterruptCostsAndGuards(t *testing.T) {
	p := testParams(t)
	base := InterruptInput{Phase: PhaseWindup, Interruptible: true, Power: 2, Cost: 16, BaseCooldown: 10000}
	r, _ := Interrupt(p, base)
	if !r.Interrupted || r.MPCost != 8 || r.Cooldown != 5000 || r.Reason != ReasonInterruptPower {
		t.Fatalf("default: %+v", r)
	}
	custom := base
	custom.OverrideOnInterrupt, custom.MPCostRatio, custom.CooldownRatio = true, 0, 2500
	if r, _ := Interrupt(p, custom); r.MPCost != 0 || r.Cooldown != 2500 {
		t.Fatalf("declared looser rule: %+v", r)
	}
	again := base
	again.AlreadyInterrupted = true
	if r, _ := Interrupt(p, again); r.Interrupted || r.MPCost != 0 || r.Reason != ReasonAlreadyInterrupted {
		t.Fatalf("second event: %+v", r)
	}
	committed := base
	committed.Phase = PhaseCommitted
	if r, _ := Interrupt(p, committed); r.Interrupted {
		t.Fatal("committed cast interrupted")
	}
	boss := base
	boss.Boss, boss.Power = true, 1
	if r, _ := Interrupt(p, boss); r.Interrupted {
		t.Fatal("power 1 broke boss stability 2")
	}
	boss.Power = 2
	if r, _ := Interrupt(p, boss); !r.Interrupted {
		t.Fatal("power 2 failed on boss")
	}
	immune := base
	immune.InterruptImmune = true
	if r, _ := Interrupt(p, immune); r.Interrupted {
		t.Fatal("interrupt-immune cast broke")
	}
	if InterruptPowerOf(p, "ROOT") != 0 || InterruptPowerOf(p, "SLOW") != 0 || InterruptPowerOf(p, "KNOCKBACK") != 2 {
		t.Fatal("interrupt powers wrong")
	}
}

// §7.0.1: a normal cleanse removes one status: mechanic-forbidden ones are
// filtered, then the longest remaining, then the smallest creation event.
func TestNormalCleanseOrder(t *testing.T) {
	p := testParams(t)
	cur := []ActiveStatus{
		{StatusID: "STUN", ExpiresAt: 99999, CreatedEvent: 1}, // not cleansable
		{StatusID: "SLOW", ExpiresAt: 9000, CreatedEvent: 7, MechanicLocked: true},
		{StatusID: "POISON_DOT", ExpiresAt: 6000, CreatedEvent: 5},
		{StatusID: "MARK", ExpiresAt: 6000, CreatedEvent: 3},
		{StatusID: "ANTI_HEAL", ExpiresAt: 4000, CreatedEvent: 2},
	}
	out, removed, err := Cleanse(p, cur)
	if err != nil {
		t.Fatal(err)
	}
	if removed.StatusID != "MARK" || len(out) != 4 {
		t.Fatalf("removed %+v, left %d", removed, len(out))
	}
	if len(cur) != 5 {
		t.Fatal("input mutated")
	}
	if _, _, err := Cleanse(p, []ActiveStatus{{StatusID: "STUN"}}); !errors.Is(err, ErrNothingToCleanse) {
		t.Fatalf("nothing cleansable: %v", err)
	}
}

// §7.0.1: unregistered status IDs are errors.
func TestUnregisteredStatusRejected(t *testing.T) {
	p := testParams(t)
	if _, _, err := ApplyControl(p, ControlInput{StatusID: "PETRIFY", Base: 1000}, ControlState{}); !errors.Is(err, ErrUnknownStatus) {
		t.Fatalf("ApplyControl: %v", err)
	}
	if _, err := StackStatus(p, nil, ActiveStatus{StatusID: "PETRIFY"}); !errors.Is(err, ErrUnknownStatus) {
		t.Fatalf("StackStatus: %v", err)
	}
	if _, _, err := Cleanse(p, []ActiveStatus{{StatusID: "PETRIFY"}}); !errors.Is(err, ErrUnknownStatus) {
		t.Fatalf("Cleanse: %v", err)
	}
}

// P0-A05 completion: each of the 13 categories has a stacking or ending case
// (and STAT_DEBUFF, ISS-302).
func TestStatusCategoryRules(t *testing.T) {
	p := testParams(t)
	stack := func(cur []ActiveStatus, in ActiveStatus) []ActiveStatus {
		t.Helper()
		out, err := StackStatus(p, cur, in)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	end := func(cur []ActiveStatus, ev EndEvent) []ActiveStatus {
		t.Helper()
		out, err := EndStatuses(p, cur, ev)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	// HARD_CC: a later stun replaces the earlier one; expiry ends it.
	s := stack(nil, ActiveStatus{StatusID: "STUN", Source: "a", ExpiresAt: 1000})
	s = stack(s, ActiveStatus{StatusID: "STUN", Source: "b", ExpiresAt: 1500})
	if len(s) != 1 || s[0].ExpiresAt != 1500 || len(end(s, EndEvent{Rule: EndExpire, At: 1500})) != 0 {
		t.Errorf("HARD_CC: %+v", s)
	}
	// ROOT and BEHAVIOR_LIMIT: removed on death (DEC-2026-072).
	s = stack(nil, ActiveStatus{StatusID: "ROOT", Source: "a", ExpiresAt: 1000})
	s = stack(s, ActiveStatus{StatusID: "SILENCE", Source: "a", ExpiresAt: 1000})
	if out, _ := ClearOnDeath(p, s); len(out) != 0 {
		t.Errorf("ROOT/BEHAVIOR_LIMIT survive death: %+v", out)
	}
	// KNOCKBACK: does not stack; ends when the displacement is done.
	s = stack(nil, ActiveStatus{StatusID: "KNOCKBACK", Source: "a", ExpiresAt: 300})
	s = stack(s, ActiveStatus{StatusID: "KNOCKBACK", Source: "b", ExpiresAt: 600})
	if len(s) != 1 || s[0].Source != "a" || len(end(s, EndEvent{Rule: EndDisplacementDone})) != 0 {
		t.Errorf("KNOCKBACK: %+v", s)
	}
	// SLOW: leaving the area ends it. ANTI_HEAL: highest kept.
	s = stack(nil, ActiveStatus{StatusID: "SLOW", Source: "a", Value: 2000, ExpiresAt: 5000})
	if len(end(s, EndEvent{Rule: EndLeaveArea})) != 0 {
		t.Error("SLOW survived leaving the area")
	}
	s = stack(nil, ActiveStatus{StatusID: "ANTI_HEAL", Source: "a", Value: 4000, ExpiresAt: 5000})
	s = stack(s, ActiveStatus{StatusID: "ANTI_HEAL", Source: "b", Value: 3000, ExpiresAt: 9000})
	if len(s) != 1 || s[0].Value != 4000 {
		t.Errorf("ANTI_HEAL: %+v", s)
	}
	// DOT (DEC-2026-084): LAYERS; the same source adds layers up to
	// max_stacks and refreshes the expiry; another source keeps its own group.
	s = stack(nil, ActiveStatus{StatusID: "POISON_DOT", Source: "a", Stacks: 1, ExpiresAt: 5000})
	s = stack(s, ActiveStatus{StatusID: "POISON_DOT", Source: "a", Stacks: 1, ExpiresAt: 7000})
	if len(s) != 1 || s[0].Stacks != 2 || s[0].ExpiresAt != 7000 {
		t.Errorf("DOT same-source layer: %+v", s)
	}
	s = stack(s, ActiveStatus{StatusID: "POISON_DOT", Source: "a", Stacks: 1, ExpiresAt: 8000})
	s = stack(s, ActiveStatus{StatusID: "POISON_DOT", Source: "a", Stacks: 1, ExpiresAt: 9000})
	if len(s) != 1 || s[0].Stacks != 3 || s[0].ExpiresAt != 9000 {
		t.Errorf("DOT capped at max_stacks with refresh: %+v", s)
	}
	s = stack(s, ActiveStatus{StatusID: "POISON_DOT", Source: "b", Stacks: 1, ExpiresAt: 9500})
	if len(s) != 2 || s[0].Stacks != 3 || s[0].ExpiresAt != 9000 || s[1].Source != "b" || s[1].Stacks != 1 {
		t.Errorf("DOT second source keeps its own group: %+v", s)
	}
	// MARK: ends when its source is lost.
	s = stack(nil, ActiveStatus{StatusID: "MARK", Source: "hunter", ExpiresAt: 9000})
	s = stack(s, ActiveStatus{StatusID: "MARK", Source: "other", ExpiresAt: 9000, MultiSource: true})
	if out := end(s, EndEvent{Rule: EndSourceLost, Source: "hunter"}); len(out) != 1 || out[0].Source != "other" {
		t.Errorf("MARK source lost: %+v", out)
	}
	// SHIELD: depleted ends it; same kind keeps the higher value.
	s = stack(nil, ActiveStatus{StatusID: "SHIELD", Source: "a", Value: 500, ExpiresAt: 9000})
	s = stack(s, ActiveStatus{StatusID: "SHIELD", Source: "b", Value: 300, ExpiresAt: 9900})
	if len(s) != 1 || s[0].Value != 500 || len(end(s, EndEvent{Rule: EndDepleted})) != 0 {
		t.Errorf("SHIELD: %+v", s)
	}
	// SUPER_ARMOR: refreshed only by its authorised source.
	s = stack(nil, ActiveStatus{StatusID: "SUPER_ARMOR", Source: "skill", ExpiresAt: 1000})
	s = stack(s, ActiveStatus{StatusID: "SUPER_ARMOR", Source: "skill", ExpiresAt: 2000})
	s = stack(s, ActiveStatus{StatusID: "SUPER_ARMOR", Source: "rogue", ExpiresAt: 5000})
	if len(s) != 1 || s[0].ExpiresAt != 2000 || s[0].Source != "skill" {
		t.Errorf("SUPER_ARMOR: %+v", s)
	}
	// BUFF_STAT: same source refreshes, another source keeps the highest; dispel ends it.
	s = stack(nil, ActiveStatus{StatusID: "BUFF_STAT", Source: "a", Value: 1000, ExpiresAt: 1000})
	s = stack(s, ActiveStatus{StatusID: "BUFF_STAT", Source: "a", Value: 800, ExpiresAt: 3000})
	if len(s) != 1 || s[0].Value != 800 || s[0].ExpiresAt != 3000 {
		t.Errorf("BUFF_STAT refresh: %+v", s)
	}
	s = stack(s, ActiveStatus{StatusID: "BUFF_STAT", Source: "b", Value: 1200, ExpiresAt: 2000})
	if len(s) != 1 || s[0].Value != 1200 || len(end(s, EndEvent{Rule: EndDispel})) != 0 {
		t.Errorf("BUFF_STAT highest: %+v", s)
	}
	// SCHOOL_RESOURCE: layers up to the maximum; leaving combat ends it.
	s = nil
	for i := range 5 {
		s = stack(s, ActiveStatus{StatusID: "SWORD_QI", Source: "self", Stacks: 1, ExpiresAt: num.Millis(1000 * (i + 1))})
	}
	if len(s) != 1 || s[0].Stacks != 3 || s[0].ExpiresAt != 5000 || len(end(s, EndEvent{Rule: EndOutOfCombat})) != 0 {
		t.Errorf("SCHOOL_RESOURCE: %+v", s)
	}
	// INSTANCE_MECHANIC: ends with the mechanic; kept through a cleanse.
	s = stack(nil, ActiveStatus{StatusID: "BOSS_MECHANIC", Source: "boss", ExpiresAt: 99999})
	if _, _, err := Cleanse(p, s); !errors.Is(err, ErrNothingToCleanse) || len(end(s, EndEvent{Rule: EndMechanicEnd})) != 0 {
		t.Errorf("INSTANCE_MECHANIC: %+v", s)
	}
	if out, _ := ClearOnMapChange(p, s); len(out) != 0 {
		t.Error("status survived a map change")
	}
	// STAT_DEBUFF (ISS-302, P2-A11): the same source refreshes, a normal
	// cleanse removes it.
	s = stack(nil, ActiveStatus{StatusID: "ATK_DOWN", Source: "boss", ExpiresAt: 3000})
	s = stack(s, ActiveStatus{StatusID: "ATK_DOWN", Source: "boss", ExpiresAt: 4000})
	if len(s) != 1 || s[0].ExpiresAt != 4000 {
		t.Errorf("STAT_DEBUFF refresh: %+v", s)
	}
	if out, gone, err := Cleanse(p, s); err != nil || gone.StatusID != "ATK_DOWN" || len(out) != 0 {
		t.Errorf("STAT_DEBUFF cleanse: %+v %+v %v", out, gone, err)
	}
}

// DEC-2026-084 and the controller ruling: two casters layering poison on the
// same target each keep their own group, layering to max_stacks and
// refreshing independently; neither adds to nor overwrites the other.
func TestLayersPerSourceGroups(t *testing.T) {
	p := testParams(t)
	var s []ActiveStatus
	apply := func(src string, at num.Millis) {
		t.Helper()
		out, err := StackStatus(p, s, ActiveStatus{StatusID: "POISON_DOT", Source: src, Stacks: 1, ExpiresAt: at + 6000})
		if err != nil {
			t.Fatal(err)
		}
		s = out
	}
	group := func(src string) ActiveStatus {
		t.Helper()
		var found []ActiveStatus
		for _, a := range s {
			if a.Source == src {
				found = append(found, a)
			}
		}
		if len(found) != 1 {
			t.Fatalf("source %s has %d groups: %+v", src, len(found), s)
		}
		return found[0]
	}
	for i := range 4 {
		apply("a", num.Millis(1000*i))
		apply("b", num.Millis(1000*i+500))
	}
	if a := group("a"); a.Stacks != 3 || a.ExpiresAt != 9000 {
		t.Errorf("caster a: %+v, want 3 layers expiring at 9000", a)
	}
	if b := group("b"); b.Stacks != 3 || b.ExpiresAt != 9500 {
		t.Errorf("caster b: %+v, want 3 layers expiring at 9500", b)
	}
	apply("a", 7000)
	if a, b := group("a"), group("b"); a.ExpiresAt != 13000 || b.ExpiresAt != 9500 || b.Stacks != 3 {
		t.Errorf("refreshing a touched b: a %+v, b %+v", a, b)
	}
	if len(s) != 2 {
		t.Errorf("groups %+v, want one per caster", s)
	}
}

func TestControlParamsValidate(t *testing.T) {
	good := testParams(t)
	muts := map[string]func(*Params){
		"dr steps":       func(p *Params) { p.Control.DRSteps = nil },
		"dr step range":  func(p *Params) { p.Control.DRSteps = []num.BPS{10000, 20000} },
		"duplicate":      func(p *Params) { p.Control.Statuses = append(p.Control.Statuses, p.Control.Statuses[0]) },
		"bad category":   func(p *Params) { p.Control.Statuses[0].Category = "NOPE" },
		"missing group":  func(p *Params) { p.Control.Statuses[0].DRGroup = "" },
		"stability":      func(p *Params) { p.Control.PlayerCastStability = 0 },
		"interrupt cost": func(p *Params) { p.Control.OnInterruptMPCost = 20000 },
	}
	for name, m := range muts {
		p := good
		p.Control.Statuses = append([]StatusDef(nil), good.Control.Statuses...)
		m(&p)
		if p.Validate() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
