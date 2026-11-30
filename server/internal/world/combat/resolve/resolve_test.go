package resolve_test

import (
	"math"
	"path/filepath"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

var formal struct {
	once   sync.Once
	bundle bind.Bundle
	steps  []string
	err    error
}

// formalBundle binds the formal configuration once.
func formalBundle(tb testing.TB) bind.Bundle {
	tb.Helper()
	f := &formal
	f.once.Do(func() {
		data := filepath.Join("..", "..", "..", "..", "..", "data")
		reg, err := schema.Load(filepath.Join(data, "schema"))
		if err != nil {
			f.err = err
			return
		}
		snap, err := (&gamedata.Loader{Schemas: reg, Clock: clock.NewFake(time.Unix(1_800_000_000, 0))}).Load(filepath.Join(data, "config"))
		if err != nil {
			f.err = err
			return
		}
		f.bundle = bind.Bind(snap)
		for _, row := range snap.ActiveRows("combat/combat_rules") {
			for _, s := range row["step_order"].([]any) {
				f.steps = append(f.steps, s.(string))
			}
		}
	})
	if f.err != nil {
		tb.Fatal(f.err)
	}
	return f.bundle
}

func newResolver(tb testing.TB, s contract.Streams) *resolve.Resolver {
	tb.Helper()
	b := formalBundle(tb)
	r, err := resolve.New(resolve.Config{Combat: b.Combat.Params, Attr: b.Attr.Params, Streams: s})
	if err != nil {
		tb.Fatal(err)
	}
	return r
}

func ent(id entity.ID, k int64, stats map[attr.StatID]int64) *entity.Entity {
	e := &entity.Entity{ID: id, Kind: entity.Monster, Alive: true}
	e.Stats.PanelVersion = uint64(id)
	for s, v := range stats {
		i, _ := s.Index()
		e.Stats.Values[i] = v
	}
	e.Attrs.SetAnchors(attr.NodeAnchors{K: k})
	e.Combat.HP = 100_000
	return e
}

// tcSkill is the §5 sample skill: coefficient 1.5, flat 20.
var tcSkill = skill.Contract{SkillID: "tc_dmg", Coefficient: 15000, FlatValue: 20, DamageType: "DIRECT"}

// tcBlockable is tcSkill made blockable (the block stream can matter).
var tcBlockable = skill.Contract{SkillID: "tc_dmg", Coefficient: 15000, FlatValue: 20, DamageType: "DIRECT", Blockable: true}

// tcAttacker has average attack 100 (ATK_MIN = ATK_MAX) and 150% crit
// multiplier; extra stats added.
func tcAttacker(extra map[attr.StatID]int64) *entity.Entity {
	m := map[attr.StatID]int64{attr.StatAtkMin: 100, attr.StatAtkMax: 100, attr.StatCritMult: 15000}
	for k, v := range extra {
		m[k] = v
	}
	return ent(1, 100, m)
}

// direct is what the formula library says for the same input on the same
// streams (the runtime must agree item by item, P1-G03).
func direct(t *testing.T, in resolve.Input, hp int64) (combat.HitResult, combat.DamageApplied) {
	t.Helper()
	p := formalBundle(t).Combat.Params
	hit, err := combat.ResolveHit(p, combat.HitInput{EventID: in.EventID, HitSeq: in.HitSeq, Attacker: in.Attacker.Stats, Target: in.Target.Stats,
		TargetAnchors: in.Target.Attrs.Anchors(), Skill: in.Contract.SkillID, Coefficient: in.Contract.Coefficient, FlatDamage: in.Contract.FlatValue,
		DamageType: in.Contract.DamageType, Scene: in.Scene, Blockable: in.Contract.Blockable, CanCrit: true}, contract.PlatformStreams{})
	if err != nil {
		t.Fatal(err)
	}
	app, err := combat.ApplyDamage(p, hit, combat.TargetState{HP: hp})
	if err != nil {
		t.Fatal(err)
	}
	return hit, app
}

func mustResolve(t *testing.T, r *resolve.Resolver, in resolve.Input) resolve.Detail {
	t.Helper()
	d, err := r.Resolve(in)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// sameAsFormula compares a runtime detail with the formula library's
// result for the same input, step by step. A roll the runtime did not need
// to derive (DEC-2026-135①: chance 0 or an unblockable hit) has the same
// step, value and stream name but no algorithm and no draws in its audit.
func sameAsFormula(t *testing.T, d resolve.Detail, hit combat.HitResult, app combat.DamageApplied) {
	t.Helper()
	hit.Rolls = slices.Clone(hit.Rolls)
	for i := range hit.Rolls {
		if i < len(d.Hit.Rolls) && d.Hit.Rolls[i].Stream.Algorithm == "" {
			s := hit.Rolls[i].Stream
			hit.Rolls[i].Stream = rng.Audit{Purpose: s.Purpose, EventID: s.EventID, Seq: s.Seq, Tag: s.Tag}
		}
	}
	if !reflect.DeepEqual(d.Hit, hit) {
		t.Fatalf("runtime hit differs from the formula library:\n got %+v\nwant %+v", d.Hit, hit)
	}
	if !slices.Equal(d.Applied.Steps, app.Steps) || d.Applied.HPDamage != app.HPDamage || d.Applied.Shielded != app.Shielded ||
		d.Applied.Raw != app.Raw || d.Applied.Mitigated != app.Mitigated || d.Applied.Critical != app.Critical || d.Applied.Lethal != app.Lethal {
		t.Fatalf("runtime application differs:\n got %+v\nwant %+v", d.Applied, app)
	}
}

// findEvent returns the first event ID from 1 whose hit crits or not as
// wanted.
func findEvent(t *testing.T, r *resolve.Resolver, mk func() resolve.Input, crit bool) resolve.Detail {
	t.Helper()
	for ev := uint64(1); ev < 200; ev++ {
		in := mk()
		in.EventID = ev
		if d := mustResolve(t, r, in); d.Hit.Critical == crit {
			return d.Clone()
		}
	}
	t.Fatalf("no event with crit=%v", crit)
	return resolve.Detail{}
}

// TC-DMG-001 on the runtime path: a normal hit 106, a critical hit 159
// (PVE), each identical to the formula library on the same streams.
func TestResolveTCDMG001(t *testing.T) {
	r := newResolver(t, nil)
	for _, c := range []struct {
		crit bool
		want int64
	}{{false, 106}, {true, 159}} {
		mk := func() resolve.Input {
			return resolve.Input{HitSeq: 1, Attacker: tcAttacker(map[attr.StatID]int64{attr.StatCritChance: 5000}),
				Target: ent(2, 100, map[attr.StatID]int64{attr.StatDef: 60}), Contract: &tcSkill, Scene: combat.ScenePVE}
		}
		d := findEvent(t, r, mk, c.crit)
		if d.Applied.HPDamage != c.want || d.Hit.Raw != 170 || d.HPAfter != 100_000-c.want {
			t.Fatalf("crit=%v: hp damage %d raw %d hp after %d, want %d 170", c.crit, d.Applied.HPDamage, d.Hit.Raw, d.HPAfter, c.want)
		}
		in := mk()
		in.EventID = d.EventID
		hit, app := direct(t, in, 100_000)
		sameAsFormula(t, d, hit, app)
	}
}

// TC-PEN-001 on the runtime path: DEF 800, armor break 20% and 40 on the
// target, penetration 25% and 100 on the attacker → effective defense 350;
// every step equals the formula library's.
func TestResolveTCPEN001(t *testing.T) {
	r := newResolver(t, nil)
	atk := tcAttacker(map[attr.StatID]int64{attr.StatPercentPen: 2500, attr.StatFlatPen: 100})
	tgt := ent(2, 100, map[attr.StatID]int64{attr.StatDef: 800, attr.StatPercentArmorBreak: 2000, attr.StatFlatArmorBreak: 40})
	if got := combat.EffectiveDefense(atk.Stats, tgt.Stats); got != 350 {
		t.Fatalf("effective defense %v, want 350", got)
	}
	in := resolve.Input{EventID: 11, HitSeq: 1, Attacker: atk, Target: tgt, Contract: &tcSkill, Scene: combat.ScenePVE}
	d := mustResolve(t, r, in)
	hit, app := direct(t, resolve.Input{EventID: 11, HitSeq: 1, Attacker: atk, Target: ent(2, 100, map[attr.StatID]int64{attr.StatDef: 800, attr.StatPercentArmorBreak: 2000, attr.StatFlatArmorBreak: 40}), Contract: &tcSkill, Scene: combat.ScenePVE}, 100_000)
	sameAsFormula(t, d, hit, app)
	if want := int64(math.Floor(170 * 100.0 / 450)); d.Applied.HPDamage != want {
		t.Fatalf("hp damage %d, want %d", d.Applied.HPDamage, want)
	}
}

// TC-CRIT-001 on the runtime path: crit 20%, resist 8%, multiplier 175%,
// crit damage reduction 20% → crits deal 170 × 1.6 × 0.625 = 170; over many
// events every hit equals the formula library's.
func TestResolveTCCRIT001(t *testing.T) {
	r := newResolver(t, nil)
	var crits, normals int
	for ev := uint64(1); ev <= 300; ev++ {
		atk := tcAttacker(map[attr.StatID]int64{attr.StatCritChance: 2000, attr.StatCritMult: 17500})
		tgtStats := map[attr.StatID]int64{attr.StatDef: 60, attr.StatCritResist: 800, attr.StatCritDamageReduce: 2000}
		in := resolve.Input{EventID: ev, HitSeq: 1, Attacker: atk, Target: ent(2, 100, tgtStats), Contract: &tcSkill, Scene: combat.ScenePVE}
		d := mustResolve(t, r, in)
		in.Target = ent(2, 100, tgtStats)
		hit, app := direct(t, in, 100_000)
		sameAsFormula(t, d, hit, app)
		switch {
		case d.Hit.Critical && d.Applied.HPDamage == 170:
			crits++
		case !d.Hit.Critical && d.Applied.HPDamage == 106:
			normals++
		default:
			t.Fatalf("event %d: crit %v damage %d", ev, d.Hit.Critical, d.Applied.HPDamage)
		}
	}
	if crits == 0 || normals == 0 || crits > 60 {
		t.Fatalf("crits %d normals %d over 300 hits at 12%%", crits, normals)
	}
}

// The steps a settlement records follow combat_rules.step_order: from the
// attack sample through death (legality and geometry are the hit
// selection's, P1-A10; P1 has no derived effects). The bound order is the
// configured one.
func TestResolveStepOrder(t *testing.T) {
	b := formalBundle(t)
	got := make([]string, 0, len(b.Combat.Params.StepOrder))
	for _, s := range b.Combat.Params.StepOrder {
		got = append(got, string(s))
	}
	if !slices.Equal(got, formal.steps) || len(got) != 17 {
		t.Fatalf("bound step order %v, configured %v", got, formal.steps)
	}
	r := newResolver(t, nil)
	d := mustResolve(t, r, resolve.Input{EventID: 3, HitSeq: 1, Attacker: tcAttacker(nil),
		Target: ent(2, 100, map[attr.StatID]int64{attr.StatDef: 60}), Contract: &tcSkill, Scene: combat.ScenePVE})
	var seen []string
	for _, s := range d.Hit.Steps {
		seen = append(seen, string(s.Step))
	}
	for _, s := range d.Applied.Steps {
		seen = append(seen, string(s.Step))
	}
	if !slices.Equal(seen, formal.steps[2:16]) {
		t.Fatalf("recorded steps %v, want %v", seen, formal.steps[2:16])
	}
	if d.Hit.FormulaVersion == "" || d.Hit.ConfigHash != b.Combat.Params.ConfigHash || d.Hit.AttackerPanelVersion != 1 || d.Hit.TargetPanelVersion != 2 {
		t.Fatalf("audit fields %+v", d.Hit)
	}
}

// RNG_COMBAT only, seeded by (event ID, hit sequence, use tag): replaying
// an event gives the same draws and damage; another hit of the same event
// draws differently.
func TestResolveCombatStreams(t *testing.T) {
	r := newResolver(t, nil)
	mk := func(seq uint64) resolve.Input {
		return resolve.Input{EventID: 42, HitSeq: seq, Attacker: ent(1, 100, map[attr.StatID]int64{attr.StatAtkMin: 80, attr.StatAtkMax: 120,
			attr.StatCritMult: 15000, attr.StatCritChance: 2000}),
			Target: ent(2, 100, map[attr.StatID]int64{attr.StatBlockChance: 1000}), Contract: &tcBlockable, Scene: combat.ScenePVE}
	}
	a := mustResolve(t, r, mk(1)).Clone()
	b := mustResolve(t, r, mk(1)).Clone()
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("replay differs:\n%+v\n%+v", a, b)
	}
	tags := []string{combat.TagAttack, combat.TagCrit, combat.TagBlock}
	if len(a.Hit.Rolls) != 3 {
		t.Fatalf("rolls %+v", a.Hit.Rolls)
	}
	for i, roll := range a.Hit.Rolls {
		s := roll.Stream
		if s.Purpose != rng.Combat || s.EventID != 42 || s.Seq != 1 || s.Tag != tags[i] {
			t.Fatalf("roll %d stream %+v", i, s)
		}
	}
	c := mustResolve(t, r, mk(2))
	if c.Hit.AttackSample == a.Hit.AttackSample {
		t.Fatal("second hit of the event drew the same attack sample")
	}
}

// Shields absorb before HP; HP damage is a non-negative integer and HP
// never goes below zero; the target's state is written back.
func TestResolveShieldThenHP(t *testing.T) {
	r := newResolver(t, nil)
	tgt := ent(2, 100, map[attr.StatID]int64{attr.StatDef: 60})
	tgt.Combat.HP = 1000
	tgt.Combat.Shields = []combat.Shield{{ID: "s1", Kind: "K", Remaining: 50, ExpiresAt: 99_999}}
	d := mustResolve(t, r, resolve.Input{EventID: 5, HitSeq: 1, Attacker: tcAttacker(nil), Target: tgt, Contract: &tcSkill, Scene: combat.ScenePVE})
	if d.Applied.Shielded != 50 || d.Applied.HPDamage != 56 || tgt.Combat.HP != 944 || len(tgt.Combat.Shields) != 0 || d.ShieldAfter != 0 || d.HPAfter != 944 {
		t.Fatalf("shield %d hp damage %d hp %d shields %v", d.Applied.Shielded, d.Applied.HPDamage, tgt.Combat.HP, tgt.Combat.Shields)
	}
	tgt.Combat.Shields = []combat.Shield{{ID: "s2", Kind: "K", Remaining: 500, ExpiresAt: 99_999}}
	d = mustResolve(t, r, resolve.Input{EventID: 5, HitSeq: 2, Attacker: tcAttacker(nil), Target: tgt, Contract: &tcSkill, Scene: combat.ScenePVE})
	if d.Applied.HPDamage != 0 || tgt.Combat.HP != 944 || d.ShieldAfter != 394 || tgt.Combat.Shields[0].Remaining != 394 {
		t.Fatalf("shield not first: %+v hp %d shields %v", d.Applied, tgt.Combat.HP, tgt.Combat.Shields)
	}
	tgt.Combat.Shields, tgt.Combat.HP = nil, 30
	d = mustResolve(t, r, resolve.Input{EventID: 5, HitSeq: 3, Attacker: tcAttacker(nil), Target: tgt, Contract: &tcSkill, Scene: combat.ScenePVE})
	if d.Applied.HPDamage != 30 || tgt.Combat.HP != 0 || !d.Applied.Lethal {
		t.Fatalf("overkill: %+v hp %d", d.Applied, tgt.Combat.HP)
	}
}

func TestResolveRejectsBadInput(t *testing.T) {
	r := newResolver(t, nil)
	if _, err := r.Resolve(resolve.Input{EventID: 1, HitSeq: 1, Attacker: tcAttacker(nil), Contract: &tcSkill, Scene: combat.ScenePVE}); err == nil {
		t.Fatal("hit without target accepted")
	}
	if _, err := r.Resolve(resolve.Input{EventID: 1, HitSeq: 1, Attacker: tcAttacker(nil), Target: ent(2, 0, nil), Contract: &tcSkill, Scene: combat.ScenePVE}); err == nil {
		t.Fatal("target without node K accepted")
	}
	if _, err := resolve.New(resolve.Config{}); err == nil {
		t.Fatal("unvalidated params accepted")
	}
}

// countingStreams counts the stream derivations of PlatformStreams.
type countingStreams struct{ n int }

func (c *countingStreams) Combat(ev, seq uint64, tag string) rng.Stream {
	c.n++
	return contract.PlatformStreams{}.Combat(ev, seq, tag)
}
func (c *countingStreams) Loot(ev, seq uint64) rng.Stream {
	return contract.PlatformStreams{}.Loot(ev, seq)
}
func (c *countingStreams) Gen(ev, seq uint64) rng.Stream {
	return contract.PlatformStreams{}.Gen(ev, seq)
}

// heldStreams hands out preallocated streams: no derivation allocates.
type heldStreams struct {
	s [3]*rng.Source
	n int
}

func (h *heldStreams) Combat(uint64, uint64, string) rng.Stream { h.n++; return h.s[h.n%3] }
func (h *heldStreams) Loot(uint64, uint64) rng.Stream           { return h.s[0] }
func (h *heldStreams) Gen(uint64, uint64) rng.Stream            { return h.s[0] }

// On-demand derivation (DEC-2026-135①) gives exactly what always deriving
// the three streams gives: over 200 hits with and without crit and block
// chances the runtime's damage, crit and block match the formula library
// on eager platform streams, and an underived roll keeps its stream name.
func TestOnDemandStreamsMatchEager(t *testing.T) {
	r := newResolver(t, nil)
	for _, c := range []struct {
		crit, block int64
		ct          *skill.Contract
	}{{0, 0, &tcSkill}, {2000, 0, &tcSkill}, {0, 3000, &tcSkill}, {2000, 3000, &tcBlockable}} {
		for seq := uint64(1); seq <= 200; seq++ {
			in := resolve.Input{EventID: 9, HitSeq: seq, Attacker: tcAttacker(map[attr.StatID]int64{attr.StatAtkMin: 80, attr.StatCritChance: c.crit}),
				Target: ent(2, 1_000_000, map[attr.StatID]int64{attr.StatDef: 60, attr.StatBlockChance: c.block}), Contract: c.ct, Scene: combat.ScenePVE}
			hit, app := direct(t, in, 1_000_000)
			d := mustResolve(t, r, in)
			if d.Hit.Final != hit.Final || d.Hit.Critical != hit.Critical || d.Hit.Blocked != hit.Blocked || d.Applied.HPDamage != app.HPDamage {
				t.Fatalf("crit %d block %d seq %d: runtime %+v, eager %+v", c.crit, c.block, seq, d.Hit, hit)
			}
			for i, roll := range d.Hit.Rolls {
				if roll.Stream.Tag != hit.Rolls[i].Stream.Tag || roll.Stream.EventID != 9 || roll.Value != hit.Rolls[i].Value {
					t.Fatalf("roll %d: %+v vs %+v", i, roll, hit.Rolls[i])
				}
			}
		}
	}
}

// The hot path allocates nothing but the random stream derivations
// (platform/rng returns each derived stream on the heap): at most 3 per hit
// (attack, crit, block; DEC-2026-135①), and the crit and block streams only
// when their chance can decide the hit. With streams that do not allocate,
// a settlement allocates nothing. A new stream must update this count.
func TestResolveAllocations(t *testing.T) {
	for _, c := range []struct {
		name          string
		crit, block   int64
		derived, want int
	}{{"no crit chance, no block chance", 0, 0, 1, 1}, {"crit chance", 2000, 0, 2, 2}, {"crit and block chance", 2000, 1000, 3, 3}} {
		cs := &countingStreams{}
		r := newResolver(t, cs)
		in := resolve.Input{EventID: 1, HitSeq: 1, Attacker: tcAttacker(map[attr.StatID]int64{attr.StatCritChance: c.crit}),
			Target: ent(2, 100, map[attr.StatID]int64{attr.StatDef: 60, attr.StatBlockChance: c.block}), Contract: &tcBlockable, Scene: combat.ScenePVE}
		in.Target.Combat.Shields = make([]combat.Shield, 0, 2)
		mustResolve(t, r, in)
		before := cs.n
		allocs := testing.AllocsPerRun(200, func() {
			in.Target.Combat.HP = 100_000
			if _, err := r.Resolve(in); err != nil {
				t.Fatal(err)
			}
		})
		per := (cs.n - before) / 201
		if allocs != float64(c.want) || per != c.derived {
			t.Fatalf("%s: %v allocations, %d stream derivations per hit; want %d and %d", c.name, allocs, per, c.want, c.derived)
		}
	}
	in := resolve.Input{EventID: 1, HitSeq: 1, Attacker: tcAttacker(map[attr.StatID]int64{attr.StatCritChance: 2000}),
		Target: ent(2, 100, map[attr.StatID]int64{attr.StatDef: 60, attr.StatBlockChance: 1000}), Contract: &tcBlockable, Scene: combat.ScenePVE}
	in.Target.Combat.Shields = make([]combat.Shield, 0, 2)
	hs := &heldStreams{s: [3]*rng.Source{rng.NewCombat(1, 1, "a"), rng.NewCombat(1, 1, "b"), rng.NewCombat(1, 1, "c")}}
	r2 := newResolver(t, hs)
	mustResolve(t, r2, in)
	if a := testing.AllocsPerRun(200, func() {
		in.Target.Combat.HP = 100_000
		if _, err := r2.Resolve(in); err != nil {
			t.Fatal(err)
		}
	}); a != 0 {
		t.Fatalf("%v allocations with non-allocating streams, want 0", a)
	}
}

func BenchmarkResolveHit(b *testing.B) {
	r := newResolver(b, nil)
	in := resolve.Input{EventID: 1, HitSeq: 1, Attacker: tcAttacker(map[attr.StatID]int64{attr.StatCritChance: 2000}),
		Target: ent(2, 100, map[attr.StatID]int64{attr.StatDef: 60}), Contract: &tcSkill, Scene: combat.ScenePVE}
	b.ReportAllocs()
	for b.Loop() {
		in.EventID++
		in.Target.Combat.HP = 100_000
		if _, err := r.Resolve(in); err != nil {
			b.Fatal(err)
		}
	}
}
