package combat

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// §8, TC-DOT-001: 5 s, one tick per second, the target leaves at 2.5 s: two
// ticks land. The first tick comes one full interval after application.
func TestDotTicksTCDOT001(t *testing.T) {
	d := DotInstance{AppliedAt: 0, ExpiresAt: 5000, Interval: 1000}
	if n := d.TotalTicks(); n != 5 {
		t.Fatalf("total ticks %d, want floor(5000/1000)=5", n)
	}
	if n := d.TicksUntil(2500); n != 2 {
		t.Fatalf("ticks until 2.5 s: %d, want 2", n)
	}
	if n := d.TicksUntil(999); n != 0 {
		t.Fatalf("first tick before one interval: %d", n)
	}
	odd := DotInstance{AppliedAt: 100, ExpiresAt: 3600, Interval: 1000}
	if odd.TotalTicks() != 3 {
		t.Fatalf("floor of 3.5 ticks = %d, want 3", odd.TotalTicks())
	}
}

// §8: a DOT locks the attacker's attack and damage bonus at commit; target
// defense, vulnerability and scene are read on every tick. DOT ticks never
// crit and are never blocked.
func TestDotSnapshotRules(t *testing.T) {
	p := testParams(t)
	attacker := snap(1, avgAttack(100, map[attr.StatID]int64{attr.StatDamageBonus: 2000, attr.StatCritChance: 7500}))
	d := NewDot("poison", "POISON_DOT", attacker, 10000, 0, 0, 5000, 1000)
	attacker.Values[0] = 999 // live attacker changes after commit: ignored
	target := snap(2, map[attr.StatID]int64{attr.StatDef: 60, attr.StatBlockChance: 4000})
	tick := func(tgt attr.Snapshot, scene SceneType) HitResult {
		t.Helper()
		r, err := DotTick(p, d, DotTickInput{Target: tgt, TargetAnchors: anchorsK(100), Scene: scene, EventID: 9, Seq: 1}, &fakeStreams{})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	r := tick(target, ScenePVE)
	if r.Final != 75 || r.Critical || r.Blocked { // floor(100 × 1.2 × 0.625)
		t.Fatalf("tick %+v, want 75 without crit or block", r)
	}
	target.Values[mustIndex(attr.StatDef)] = 100
	if r := tick(target, ScenePVP); r.Final != 54 { // 120 × 0.5 × 0.9
		t.Fatalf("tick after defense and scene change: %d, want 54", r.Final)
	}
	if d.CanCrit || d.CanLifesteal || d.CanTrigger {
		t.Fatal("DOT defaults must forbid crit, lifesteal and derived triggers")
	}
}

// 04§7.3 毒蚀: each layer deals the per-layer coefficient every second, so a
// tick resolves once at coefficient × layers (DEC-2026-084).
func TestDotTickScalesWithStacks(t *testing.T) {
	p := testParams(t)
	attacker := snap(1, avgAttack(100, nil))
	target := snap(2, map[attr.StatID]int64{attr.StatDef: 60})
	tick := func(stacks int, coef num.RatioFP) int64 {
		t.Helper()
		d := NewDot("poison", "POISON_DOT", attacker, coef, 0, 0, 6000, 1000)
		d.Stacks = stacks
		r, err := DotTick(p, d, DotTickInput{Target: target, TargetAnchors: anchorsK(100), Scene: ScenePVE, EventID: 9, Seq: 1}, &fakeStreams{})
		if err != nil {
			t.Fatal(err)
		}
		return r.Final
	}
	one, three := tick(1, 10000), tick(3, 10000)
	if one <= 0 || three != tick(1, 30000) {
		t.Fatalf("1 layer %d, 3 layers %d: want 3 layers = one tick at 3 × the coefficient", one, three)
	}
	if tick(0, 10000) != one {
		t.Fatal("an unset layer count must count as one layer")
	}
}

func mustIndex(s attr.StatID) int {
	i, _ := s.Index()
	return int(i)
}

// §8: refreshing a same-source DOT extends its expiry without extra ticks.
func TestDotRefreshExtendsOnly(t *testing.T) {
	d := DotInstance{Source: "a", AppliedAt: 0, ExpiresAt: 5000, Interval: 1000}
	r, err := RefreshDot(d, DotInstance{Source: "a", AppliedAt: 2500, ExpiresAt: 7500, Interval: 1000})
	if err != nil {
		t.Fatal(err)
	}
	if r.ExpiresAt != 7500 || r.AppliedAt != 0 || r.TicksUntil(7500) != 7 {
		t.Fatalf("refresh %+v: want expiry 7500 on the original schedule (7 ticks)", r)
	}
	if r.TicksUntil(2500) != d.TicksUntil(2500) {
		t.Fatal("refresh added ticks")
	}
	if _, err := RefreshDot(d, DotInstance{Source: "b", ExpiresAt: 9000, Interval: 1000}); err == nil {
		t.Fatal("refresh from another source accepted")
	}
}

func triggers() []Trigger {
	return []Trigger{
		{ID: "set4.crit", Source: "set.qingming", On: TriggerOnCrit, EffectID: "eff.slash", Emits: []string{TriggerOnHit, TriggerOnCrit}},
		{ID: "unique.hit", Source: "unique.blade", On: TriggerOnHit, EffectID: "eff.bolt", MinInterval: 1000, Emits: []string{TriggerOnHit}},
	}
}

func evaluate(t *testing.T, p Params, st TriggerState, ev TriggerEvent, ts []Trigger) ([]DerivedEvent, []DroppedTrigger, TriggerState) {
	t.Helper()
	f, d, next, err := EvaluateTriggers(p, st, ev, ts)
	if err != nil {
		t.Fatal(err)
	}
	return f, d, next
}

// §8.1, TC-TRIG-001: a crit basic attack meets two trigger sources; each
// resolves once; one derived hit crits again and triggers nothing.
func TestTriggersTCTRIG001(t *testing.T) {
	p := testParams(t)
	ts := triggers()
	var st TriggerState
	var fired []DerivedEvent
	for _, kind := range []string{TriggerOnHit, TriggerOnCrit} {
		f, _, next := evaluate(t, p, st, TriggerEvent{RootID: 1, Depth: 0, Kind: kind, Target: "dummy", At: 0}, ts)
		fired, st = append(fired, f...), next
	}
	if len(fired) != 2 || fired[0].Depth != 1 || fired[0].RootID != 1 {
		t.Fatalf("fired %+v, want two depth-1 events of root 1", fired)
	}
	f, d, _ := evaluate(t, p, st, TriggerEvent{RootID: 1, Depth: 1, Kind: TriggerOnCrit, Target: "dummy", At: 0}, ts)
	if len(f) != 0 || len(d) != 0 {
		t.Fatalf("derived crit triggered %+v %+v", f, d)
	}
}

// §8.1: one trigger source fires once per target per root event; another
// target in the same root still fires; across roots the ICD applies, with
// the 0.5 s default when none is declared.
func TestTriggerPerRootAndICD(t *testing.T) {
	p := testParams(t)
	ts := []Trigger{{ID: "t", Source: "s", On: TriggerOnHit, EffectID: "e"}}
	var st TriggerState
	f, _, st := evaluate(t, p, st, TriggerEvent{RootID: 1, Kind: TriggerOnHit, Target: "a", At: 0}, ts)
	g, _, st := evaluate(t, p, st, TriggerEvent{RootID: 1, Kind: TriggerOnHit, Target: "a", At: 0}, ts)
	h, _, st := evaluate(t, p, st, TriggerEvent{RootID: 1, Kind: TriggerOnHit, Target: "b", At: 0}, ts)
	if len(f) != 1 || len(g) != 0 || len(h) != 1 {
		t.Fatalf("same root: %d %d %d, want 1 0 1", len(f), len(g), len(h))
	}
	if f, _, _ := evaluate(t, p, st, TriggerEvent{RootID: 2, Kind: TriggerOnHit, Target: "a", At: 499}, ts); len(f) != 0 {
		t.Fatal("default ICD of 0.5 s ignored")
	}
	if f, _, _ := evaluate(t, p, st, TriggerEvent{RootID: 2, Kind: TriggerOnHit, Target: "a", At: 500}, ts); len(f) != 1 {
		t.Fatal("trigger blocked after the default ICD")
	}
	if err := ValidateTriggers(p, []Trigger{{ID: "fast", On: TriggerOnHit, EffectID: "e", MinInterval: 400}}); err == nil {
		t.Fatal("ICD below the 0.5 s floor accepted")
	}
	if err := ValidateTriggers(p, []Trigger{{ID: "ok", On: TriggerOnHit, EffectID: "e", MinInterval: 500}}); err != nil {
		t.Fatalf("ICD at the floor rejected: %v", err)
	}
}

// §8.1: the sixth derived resolution of one character within a second is
// dropped and logged, not queued.
func TestTriggerRateCap(t *testing.T) {
	p := testParams(t)
	var ts []Trigger
	for _, id := range []string{"a", "b", "c", "d", "e", "f"} {
		ts = append(ts, Trigger{ID: id, Source: id, On: TriggerOnHit, EffectID: "e"})
	}
	f, d, st := evaluate(t, p, TriggerState{}, TriggerEvent{RootID: 1, Kind: TriggerOnHit, Target: "x", At: 100}, ts)
	if len(f) != 5 || len(d) != 1 || d[0].TriggerID != "f" || d[0].Reason != DropRateCap {
		t.Fatalf("fired %d dropped %+v", len(f), d)
	}
	if f, _, _ := evaluate(t, p, st, TriggerEvent{RootID: 2, Kind: TriggerOnHit, Target: "x", At: 1099}, ts[5:]); len(f) != 0 {
		t.Fatal("cap window ended early")
	}
	if f, _, _ := evaluate(t, p, st, TriggerEvent{RootID: 2, Kind: TriggerOnHit, Target: "x", At: 1100}, ts[5:]); len(f) != 1 {
		t.Fatal("dropped trigger was queued or window never ended")
	}
}

// §8.1: trigger chains that can come back to themselves are rejected.
func TestValidateTriggerGraph(t *testing.T) {
	p := testParams(t)
	if err := ValidateTriggerGraph(p, triggers()); !errors.Is(err, ErrTriggerCycle) {
		t.Fatalf("self-feeding crit trigger: %v", err)
	}
	acyclic := []Trigger{
		{ID: "a", On: TriggerOnKill, EffectID: "heal", Emits: []string{"HEAL"}},
		{ID: "b", On: TriggerOnHit, EffectID: "dmg", Emits: []string{TriggerOnKill}},
	}
	if err := ValidateTriggerGraph(p, acyclic); err != nil {
		t.Fatalf("acyclic graph rejected: %v", err)
	}
	loop := append(acyclic, Trigger{ID: "c", On: "HEAL", EffectID: "zap", Emits: []string{TriggerOnHit}})
	if err := ValidateTriggerGraph(p, loop); !errors.Is(err, ErrTriggerCycle) {
		t.Fatalf("three-step loop: %v", err)
	}
}

// §4.4 and 05_technology/01 §4, TC-ORDER-001: a status expiry, a heal and a
// lethal hit at the same instant resolve in the stable event order; a
// thousand shuffles give the same order and the same outcome.
func TestStableEventOrderTCORDER001(t *testing.T) {
	events := []OrderKey{
		{At: 1000, Class: ClassDamage, Source: "boss", Seq: 3},
		{At: 1000, Class: ClassHeal, Source: "healer", Seq: 2},
		{At: 1000, Class: ClassStatusExpire, Source: "shield", Seq: 1},
		{At: 999, Class: ClassDerived, Source: "z", Seq: 9},
		{At: 1000, Class: ClassDamage, Source: "adds", Seq: 4},
	}
	want := slices.Clone(events)
	SortEvents(want)
	if want[0].At != 999 || want[1].Class != ClassStatusExpire || want[3].Source != "boss" || want[4].Class != ClassHeal {
		t.Fatalf("order %+v", want)
	}
	outcome := func(order []OrderKey) int64 {
		hp, shield := int64(100), int64(50)
		for _, e := range order {
			switch e.Class {
			case ClassStatusExpire:
				shield = 0
			case ClassHeal:
				hp = min(hp+30, 120)
			case ClassDamage:
				dmg := int64(60)
				absorbed := min(shield, dmg)
				shield -= absorbed
				hp -= dmg - absorbed
			}
		}
		return hp
	}
	r := rng.NewCombat(1, 2, "shuffle")
	base := outcome(want)
	for range 1000 {
		got := slices.Clone(events)
		for i := len(got) - 1; i > 0; i-- {
			j := r.IntN(i + 1)
			got[i], got[j] = got[j], got[i]
		}
		SortEvents(got)
		if !reflect.DeepEqual(got, want) || outcome(got) != base {
			t.Fatalf("order not stable: %+v", got)
		}
	}
	if CompareOrder(events[0], events[0]) != 0 {
		t.Fatal("compare not reflexive")
	}
	_ = num.Millis(0)
}
