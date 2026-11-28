package combat

import (
	"errors"
	"math"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// standardHit is the §5 sample: average attack 100, coefficient 1.5, flat
// 20, DEF 60, K 100.
func standardHit(scene SceneType, crit bool) HitInput {
	atk := map[attr.StatID]int64{}
	if crit {
		atk[attr.StatCritChance] = 5000
	}
	return HitInput{
		EventID: 1, HitSeq: 1,
		Attacker:      snap(3, avgAttack(100, atk)),
		Target:        snap(4, map[attr.StatID]int64{attr.StatDef: 60}),
		TargetAnchors: anchorsK(100),
		Coefficient:   15000,
		FlatDamage:    20,
		Scene:         scene,
		CanCrit:       true,
		Steps:         StepOrder(),
	}
}

func mustHit(t testing.TB, p Params, in HitInput, s contract.Streams) HitResult {
	t.Helper()
	r, err := ResolveHit(p, in, s)
	if err != nil {
		t.Fatalf("ResolveHit: %v", err)
	}
	return r
}

// TC-DMG-001: PVE 106, crit 159; PVP 95, crit 143.
func TestResolveHitTCDMG001(t *testing.T) {
	p := testParams(t)
	cases := []struct {
		scene SceneType
		crit  bool
		want  int64
	}{{ScenePVE, false, 106}, {ScenePVE, true, 159}, {ScenePVP, false, 95}, {ScenePVP, true, 143}}
	for _, c := range cases {
		r := mustHit(t, p, standardHit(c.scene, c.crit), &fakeStreams{})
		if r.Final != c.want || r.Critical != c.crit {
			t.Errorf("%s crit=%v: final %d crit %v, want %d", c.scene, c.crit, r.Final, r.Critical, c.want)
		}
		if r.Raw != 170 {
			t.Errorf("raw R = %d, want 170", r.Raw)
		}
		if r.FormulaVersion != p.FormulaVersion || r.ConfigHash != p.ConfigHash || r.AttackerPanelVersion != 3 || r.TargetPanelVersion != 4 {
			t.Errorf("audit fields missing: %+v", r)
		}
		if len(r.Steps) == 0 || r.Steps[len(r.Steps)-1].Step != StepBlock {
			t.Errorf("steps do not end at block: %v", r.Steps)
		}
		if len(r.Rolls) != 3 {
			t.Errorf("rolls = %d, want attack, crit and block", len(r.Rolls))
		}
	}
}

// TC-PEN-001: DEF 800, armor break 20% and 40, penetration 25% and 100 →
// effective defense 350. Armor break is a debuff on the target; penetration
// belongs to the attacker (§10.3).
func TestEffectiveDefenseTCPEN001(t *testing.T) {
	atk := snap(1, map[attr.StatID]int64{attr.StatPercentPen: 2500, attr.StatFlatPen: 100})
	def := snap(1, map[attr.StatID]int64{attr.StatDef: 800, attr.StatPercentArmorBreak: 2000, attr.StatFlatArmorBreak: 40})
	if got := EffectiveDefense(atk, def); got != 350 {
		t.Fatalf("effective defense = %v, want 350", got)
	}
	big := snap(1, map[attr.StatID]int64{attr.StatFlatPen: 10000})
	if got := EffectiveDefense(big, def); got != 0 {
		t.Fatalf("negative defense not clamped: %v", got)
	}
}

// TC-CRIT-001: crit 20%, resist 8%, multiplier 175%, crit-damage reduction
// 20% → effective 12%, multiplier 160%, expectation 1.072.
// TC-CAP-001: 83% capped to 75%, minus resist 20% → 55%. TC-CAP-005: 60%.
func TestCritTerms(t *testing.T) {
	p := testParams(t)
	cases := []struct {
		crit, resist, mult, cdr int64
		wantP                   num.BPS
		wantM, wantE            float64
	}{
		{2000, 800, 17500, 2000, 1200, 1.6, 1.072},
		{8300, 2000, 15000, 0, 5500, 1.5, 1.275},
		{6000, 0, 15000, 0, 6000, 1.5, 1.3},
		{500, 900, 15000, 0, 0, 1.5, 1},
	}
	for _, c := range cases {
		a := snap(1, map[attr.StatID]int64{attr.StatCritChance: c.crit, attr.StatCritMult: c.mult})
		d := snap(1, map[attr.StatID]int64{attr.StatCritResist: c.resist, attr.StatCritDamageReduce: c.cdr})
		ct := CritTerms(p, a, d)
		if ct.Chance != c.wantP || math.Abs(ct.Multiplier-c.wantM) > 1e-12 || math.Abs(ct.Expected-c.wantE) > 1e-12 {
			t.Errorf("crit %d resist %d: got %+v, want %d %v %v", c.crit, c.resist, ct, c.wantP, c.wantM, c.wantE)
		}
	}
}

// theoretical returns the unfloored value after the last step.
func theoretical(r HitResult) float64 { return r.Steps[len(r.Steps)-1].Value }

// §11 sensitivity table, six rows (no crit unless stated).
func TestSensitivityTable(t *testing.T) {
	p := testParams(t)
	run := func(mut func(*HitInput)) float64 {
		in := standardHit(ScenePVE, false)
		in.CanCrit = false
		mut(&in)
		return theoretical(mustHit(t, p, in, &fakeStreams{high: true}))
	}
	noFlat := func(in *HitInput) { in.FlatDamage = 0 }
	base := run(noFlat)
	if r := run(func(in *HitInput) { noFlat(in); in.Attacker = snap(3, avgAttack(110, nil)) }) / base; math.Abs(r-1.10) > 1e-12 {
		t.Errorf("attack +10%%: ratio %v, want 1.10", r)
	}
	withFlat := run(func(*HitInput) {})
	if r := run(func(in *HitInput) { in.Coefficient = 16500 }) / withFlat; r <= 1.08 || r >= 1.10 {
		t.Errorf("coefficient 1.5→1.65: ratio %v, want a little under +10%%", r)
	}
	if r := run(func(in *HitInput) { in.Target = snap(4, map[attr.StatID]int64{attr.StatDef: 66}) }) / withFlat; math.Abs(r-1+0.0361) > 0.0001 {
		t.Errorf("DEF 60→66: ratio %v, want −3.61%%", r)
	}
	if r := run(func(in *HitInput) { in.TargetAnchors = anchorsK(120) }) / withFlat; math.Abs(r-1-0.0667) > 0.0001 {
		t.Errorf("K 100→120: ratio %v, want +6.67%%", r)
	}
	if r := run(func(in *HitInput) {
		in.Target = snap(4, map[attr.StatID]int64{attr.StatDef: 60, attr.StatDamageReduction: 1000})
	}) / withFlat; math.Abs(r-0.9) > 1e-12 {
		t.Errorf("reduction 0→10%%: ratio %v, want 0.90", r)
	}
	tgt := snap(4, nil)
	e5 := CritTerms(p, snap(1, map[attr.StatID]int64{attr.StatCritChance: 500, attr.StatCritMult: 15000}), tgt).Expected
	e10 := CritTerms(p, snap(1, map[attr.StatID]int64{attr.StatCritChance: 1000, attr.StatCritMult: 15000}), tgt).Expected
	if e5 != 1.025 || e10 != 1.05 || math.Abs(e10/e5-1-0.0244) > 0.0001 {
		t.Errorf("crit 5%%→10%%: %v→%v", e5, e10)
	}
}

// §4.1: K is the target node's anchor; doubling the target's actual DEF does
// not change K.
func TestKFromTargetNodeAnchor(t *testing.T) {
	p := testParams(t)
	in := standardHit(ScenePVE, false)
	r1 := mustHit(t, p, in, &fakeStreams{})
	in.Target = snap(4, map[attr.StatID]int64{attr.StatDef: 120})
	r2 := mustHit(t, p, in, &fakeStreams{})
	k1, k2 := stepValue(r1, StepDefense)/stepValue(r1, StepVulnerability), stepValue(r2, StepDefense)/stepValue(r2, StepVulnerability)
	if math.Abs(k1-100.0/160) > 1e-12 || math.Abs(k2-100.0/220) > 1e-12 {
		t.Fatalf("defense multipliers %v, %v; K must stay 100", k1, k2)
	}
	in.TargetAnchors = attr.NodeAnchors{}
	if _, err := ResolveHit(p, in, &fakeStreams{}); err == nil {
		t.Fatal("missing K accepted")
	}
}

func stepValue(r HitResult, s Step) float64 {
	for _, v := range r.Steps {
		if v.Step == s {
			return v.Value
		}
	}
	return math.NaN()
}

// §4.3: only blockable direct hits roll block; DOT, environment and transfer
// damage never do.
func TestBlockOnlyForBlockableHits(t *testing.T) {
	p := testParams(t)
	in := standardHit(ScenePVE, false)
	in.Target = snap(4, map[attr.StatID]int64{attr.StatDef: 60, attr.StatBlockChance: 4000, attr.StatBlockReduction: 3000})
	in.Blockable = true
	r := mustHit(t, p, in, &fakeStreams{})
	if !r.Blocked || r.Final != 74 { // floor(106.25 × 0.7)
		t.Fatalf("blockable: blocked %v final %d, want true 74", r.Blocked, r.Final)
	}
	in.Blockable = false
	r = mustHit(t, p, in, &fakeStreams{})
	if r.Blocked || r.Final != 106 {
		t.Fatalf("unblockable (DOT/environment/transfer): blocked %v final %d", r.Blocked, r.Final)
	}
}

// §4.3: zero damage stays zero.
func TestZeroDamageNotForcedToOne(t *testing.T) {
	p := testParams(t)
	in := standardHit(ScenePVE, false)
	in.Attacker = snap(3, avgAttack(0, nil))
	in.FlatDamage = 0
	if r := mustHit(t, p, in, &fakeStreams{}); r.Final != 0 {
		t.Fatalf("final %d, want 0", r.Final)
	}
}

// §4.4: a step order differing from the built-in one is a formula version
// mismatch.
func TestStepOrderMismatchRejected(t *testing.T) {
	p := testParams(t)
	in := standardHit(ScenePVE, false)
	in.Steps = StepOrder()
	in.Steps[5], in.Steps[6] = in.Steps[6], in.Steps[5]
	if _, err := ResolveHit(p, in, &fakeStreams{}); !errors.Is(err, ErrFormulaVersionMismatch) {
		t.Fatalf("got %v, want ErrFormulaVersionMismatch", err)
	}
	bad := p
	bad.StepOrder = in.Steps
	if err := bad.Validate(); !errors.Is(err, ErrFormulaVersionMismatch) {
		t.Fatalf("Validate: got %v", err)
	}
}

// Architecture rule D5: a hit draws a fixed number of values, crit or not.
func TestDrawCountIndependentOfOutcome(t *testing.T) {
	p := testParams(t)
	lo, hi := &fakeStreams{}, &fakeStreams{high: true}
	mustHit(t, p, standardHit(ScenePVE, true), lo)
	mustHit(t, p, standardHit(ScenePVE, true), hi)
	if len(lo.used) != len(hi.used) {
		t.Fatalf("streams used: %d vs %d", len(lo.used), len(hi.used))
	}
	for i := range lo.used {
		if lo.used[i].draws != hi.used[i].draws || lo.used[i].tag != hi.used[i].tag {
			t.Fatalf("stream %d differs: %+v vs %+v", i, lo.used[i], hi.used[i])
		}
	}
	// Same event and real streams: replay is identical.
	a := mustHit(t, p, standardHit(ScenePVE, true), contract.PlatformStreams{})
	b := mustHit(t, p, standardHit(ScenePVE, true), contract.PlatformStreams{})
	if a.Final != b.Final || a.Critical != b.Critical {
		t.Fatal("replay differs")
	}
}

func TestResolveHitRejectsBadInput(t *testing.T) {
	p := testParams(t)
	in := standardHit("NOPE", false)
	if _, err := ResolveHit(p, in, &fakeStreams{}); err == nil {
		t.Fatal("unknown scene accepted")
	}
	in = standardHit(ScenePVE, false)
	in.Attacker = snap(3, map[attr.StatID]int64{attr.StatAtkMin: 10, attr.StatAtkMax: 5})
	if _, err := ResolveHit(p, in, &fakeStreams{}); err == nil {
		t.Fatal("inverted attack range accepted")
	}
	if _, err := ResolveHit(Params{}, standardHit(ScenePVE, false), &fakeStreams{}); err == nil {
		t.Fatal("invalid params accepted")
	}
}

// BenchmarkResolveHit: P0-A03 budget 300 ns and zero allocations. Streams
// are pre-derived so the benchmark measures the formula, not SHA-256.
func BenchmarkResolveHit(b *testing.B) {
	p := testParams(b)
	in := standardHit(ScenePVP, true)
	in.Blockable = true
	in.StepBuf = make([]StepValue, 0, 32)
	in.RollBuf = make([]contract.RollStep, 0, 4)
	s := &reusableStreams{}
	b.ReportAllocs()
	for b.Loop() {
		s.reset()
		if _, err := ResolveHit(p, in, s); err != nil {
			b.Fatal(err)
		}
	}
}

type reusableStreams struct {
	streams [3]fakeStream
	n       int
}

func (r *reusableStreams) reset() { r.n = 0; r.streams = [3]fakeStream{} }
func (r *reusableStreams) Combat(_, _ uint64, tag string) rngStream {
	s := &r.streams[r.n%3]
	s.tag = tag
	r.n++
	return s
}
func (r *reusableStreams) Loot(_, _ uint64) rngStream { return &r.streams[0] }
func (r *reusableStreams) Gen(_, _ uint64) rngStream  { return &r.streams[0] }
