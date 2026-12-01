package combat

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
)

// checkTerms asserts the terms chain (value = previous × factor + add)
// reproduces every recorded step value and ends on final (rule D2: the
// steps multiplied and added restore the result, P1-A20).
func checkTerms(t *testing.T, name string, terms []Term, steps []StepValue, final int64) {
	t.Helper()
	if len(terms) == 0 {
		t.Fatalf("%s: no terms", name)
	}
	byStep := map[Step]float64{}
	for _, s := range steps {
		byStep[s.Step] = s.Value
	}
	if got := Reconstruct(terms); got != float64(final) {
		t.Errorf("%s: terms restore %v, want %d", name, got, final)
	}
	v := 0.0
	for _, tm := range terms {
		v = v*tm.Factor + tm.Add
		if v != tm.Value {
			t.Errorf("%s: step %s value %v, chain gives %v", name, tm.Step, tm.Value, v)
		}
		if want, ok := byStep[tm.Step]; ok && want != tm.Value {
			t.Errorf("%s: step %s term value %v, formula step %v", name, tm.Step, tm.Value, want)
		}
		delete(byStep, tm.Step)
	}
	for s := range byStep {
		if s != StepShieldCapacity {
			t.Errorf("%s: formula step %s has no term", name, s)
		}
	}
}

// Every hit's terms restore its steps and final damage: crits, blocks,
// defense, reduction, scene and flat damage; a DOT tick too.
func TestHitTermsRestoreFinal(t *testing.T) {
	p := testParams(t)
	block := map[attr.StatID]int64{attr.StatDef: 60, attr.StatBlockChance: 10_000, attr.StatBlockReduction: 3000,
		attr.StatDamageReduction: 1200, attr.StatVulnerability: 500}
	cases := map[string]struct {
		in   HitInput
		high bool
	}{
		"plain": {in: standardHit(ScenePVE, false)},
		"crit":  {in: standardHit(ScenePVP, true), high: false},
		"blocked": {in: func() HitInput {
			h := standardHit(ScenePVE, false)
			h.Target = snap(4, block)
			h.Blockable = true
			return h
		}()},
	}
	for name, c := range cases {
		s := &fakeStreams{high: c.high}
		hit := mustHit(t, p, c.in, s)
		terms, err := HitTerms(p, c.in, hit)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		checkTerms(t, name, terms, hit.Steps, hit.Final)
	}
	dot := DotInstance{StatusID: "poison", Attacker: snap(3, avgAttack(100, nil)), Coefficient: 3000, Stacks: 2}
	tin := DotTickInput{Target: snap(4, map[attr.StatID]int64{attr.StatDef: 60}), TargetAnchors: anchorsK(100), Scene: ScenePVE, EventID: 9, Seq: 1}
	hit, err := DotTick(p, dot, tin, contract.PlatformStreams{})
	if err != nil {
		t.Fatal(err)
	}
	terms, err := HitTerms(p, dot.HitInput(tin), hit)
	if err != nil {
		t.Fatal(err)
	}
	checkTerms(t, "dot", terms, hit.Steps, hit.Final)
}

// Random hits over a spread of panels: the chain is exact every time.
func TestHitTermsRandomPanels(t *testing.T) {
	p := testParams(t)
	for i := range uint64(200) {
		in := standardHit(ScenePVE, true)
		in.EventID, in.HitSeq = 1000+i, 1
		in.Attacker = snap(1, avgAttack(int64(50+i*37%900), map[attr.StatID]int64{attr.StatCritChance: int64(i * 53 % 10_000),
			attr.StatCritMult: 15_000 + int64(i*11%5000), attr.StatDamageBonus: int64(i * 7 % 3000)}))
		in.Target = snap(2, map[attr.StatID]int64{attr.StatDef: int64(i * 13 % 400), attr.StatDamageReduction: int64(i * 3 % 2000)})
		hit := mustHit(t, p, in, contract.PlatformStreams{})
		terms, err := HitTerms(p, in, hit)
		if err != nil {
			t.Fatal(err)
		}
		checkTerms(t, "random", terms, hit.Steps, hit.Final)
	}
}

// A shield's terms restore its theoretical value, the self scaling and the
// amount actually added after the single cap and total capacity.
func TestShieldTermsRestoreEffective(t *testing.T) {
	p := testParams(t)
	tgt := TargetState{HP: 10000, Shields: []Shield{{ID: "a", Kind: "A", Remaining: 3500, ExpiresAt: 9000}}}
	ins := []ShieldInput{
		{Caster: healer(100, 0, 1000), Target: patient(10000, 0, 0), Scene: ScenePVE, Coefficient: 20000, Flat: 100, MaxHPRatio: 500, Kind: "B", ID: "b"},
		{Caster: healer(0, 0, 0), Target: patient(10000, 0, 0), Scene: ScenePVE, MaxHPRatio: 1200, Kind: "B", ID: "b"},
		{Caster: healer(100, 0, 0), Target: patient(10000, 0, 0), Scene: ScenePVP, MaxHPRatio: 4000, Kind: "C", ID: "c", SelfCast: true, CasterInPVPCombat: true},
	}
	for i, in := range ins {
		res, _, err := ResolveShield(p, in, tgt)
		if err != nil {
			t.Fatal(err)
		}
		terms, err := ShieldTerms(p, in, res)
		if err != nil {
			t.Fatal(err)
		}
		checkTerms(t, "shield", terms, res.Steps[:len(res.Steps)-1], res.Effective)
		if last := terms[len(terms)-1]; last.Step != StepShieldCapacity || last.Value != float64(res.Effective) {
			t.Errorf("shield %d: last term %+v, effective %d", i, last, res.Effective)
		}
	}
}

var _ rng.Stream = (*fakeStream)(nil)
