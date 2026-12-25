package combattest

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/affix"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/spawn"
)

// P2-A10 on the formal configuration: the elite skills E01 and E02 (10
// §4), the elite distances, and the six variant affixes (10 §6).

// quiet places a monster of tpl at at that pulls nobody (aggro 0): the
// test submits its casts. Its skill_ids stay (the first is its basic
// attack).
func (f *fixture) quiet(tpl string, at api.Vec2, a *affix.Affix) *entity.Entity {
	f.tb.Helper()
	e := f.monster(tpl, at)
	if a != nil {
		if err := spawn.Affixed(&e, a); err != nil {
			f.fatalf("%v", err)
		}
	}
	e.Mob.Aggro = 0 // scans pull nobody; the test submits the casts
	return f.add(e)
}

func (f *fixture) affixes() *affix.Set {
	f.tb.Helper()
	s, err := affix.SetFrom(f.env.src.ActiveRows(affix.Table))
	if err != nil {
		f.fatalf("%v", err)
	}
	return s
}

func (f *fixture) affix(id string) *affix.Affix {
	f.tb.Helper()
	a, ok := f.affixes().Get(id)
	if !ok {
		f.fatalf("no affix %s", id)
	}
	return a
}

// monsterCast submits a monster cast through the scene's AI host entry.
func (f *fixture) monsterCast(m *entity.Entity, skill api.SkillID, target api.EntityID) {
	f.tb.Helper()
	if code := f.sc.Cast(m, skill, entity.ID(target)); code != 0 {
		f.fatalf("monster cast %s refused: %s", skill, code)
	}
}

func (f *fixture) hitsBy(src api.EntityID, skill api.SkillID) map[api.EntityID][]Hit {
	out := map[api.EntityID][]Hit{}
	for _, h := range f.hits {
		if h.Source == src && h.Ref.Skill == skill {
			out[h.Report.Target] = append(out[h.Report.Target], h)
		}
	}
	return out
}

func statusExpiry(e *entity.Entity, status string) (num.Millis, bool) {
	for i := range e.Combat.Effects {
		if e.Combat.Effects[i].Status == status {
			return e.Combat.Effects[i].ExpiresAt, true
		}
	}
	return 0, false
}

func statOf(e *entity.Entity, id attr.StatID) int64 {
	v, _ := e.Stats.Get(id)
	return v
}

// E01 扇形重击 (10 §4): 0.9 s windup, 120°/4 m, at most 5 targets, 220%,
// stun 0.6 s on hit; a target that sidesteps out of the fan during the
// windup is not hit; one beyond the radius or the angle neither.
func TestE01FanSmash(t *testing.T) {
	const smash api.SkillID = "e01_m104"
	f := New(t, Options{Seed: 1}).(*fixture)
	mob := f.quiet("m104", api.Vec2{}, nil)
	inside := []api.Vec2{{X: 3000}, {X: 2000, Y: 1000}, {X: 2000, Y: -1000}, {X: 3500, Y: 500}, {X: 1500}, {X: 2500, Y: -500}}
	var in []api.EntityID
	for _, p := range inside {
		in = append(in, f.Caster(CasterSpec{At: p}))
	}
	far := f.Caster(CasterSpec{At: api.Vec2{X: 4600}})
	side := f.Caster(CasterSpec{At: api.Vec2{Y: 3000}})
	dodger := f.Caster(CasterSpec{At: api.Vec2{X: 1000, Y: 100}})
	start := f.Now()
	f.monsterCast(mob, smash, in[0])
	f.Advance(450)
	if n := len(f.hitsBy(api.EntityID(mob.ID), smash)); n != 0 {
		t.Fatalf("%d targets hit inside the windup", n)
	}
	f.Move(dodger, api.Vec2{X: 1000, Y: -4000}) // sidestep out of the fan
	f.Advance(600)
	got := f.hitsBy(api.EntityID(mob.ID), smash)
	if len(got) != 5 {
		t.Fatalf("%d targets hit, want 5 (max_targets): %v", len(got), got)
	}
	for _, id := range []api.EntityID{far, side, dodger} {
		if len(got[id]) != 0 {
			t.Errorf("entity %d outside the fan was hit", id)
		}
	}
	for id, hs := range got {
		h := hs[0]
		if h.At-start < 900 || h.At-start >= 950 {
			t.Errorf("hit on %d at +%d ms, want at the 900 ms commit", id, h.At-start)
		}
		if h.Report.BaseCoefficient != 22000 {
			t.Errorf("coefficient %d, want 22000", h.Report.BaseCoefficient)
		}
		e := f.ent(id)
		exp, ok := statusExpiry(e, "stun")
		ten := statOf(e, attr.StatTenacity)
		if !ok || (ten == 0 && exp-h.At != 600) || exp-h.At > 600 || exp <= h.At {
			t.Errorf("entity %d stun until %d (hit %d, tenacity %d), want 0.6 s", id, exp, h.At, ten)
		}
	}
}

// E02 毒域 (10 §4): 35% a second for 5 s in a 3 m circle, at most 8
// targets a tick, slowed 15% inside; leaving ends both.
func TestE02PoisonField(t *testing.T) {
	const field api.SkillID = "e02_m105"
	f := New(t, Options{Seed: 1}).(*fixture)
	mob := f.quiet("m105", api.Vec2{}, nil)
	centre := api.Vec2{X: 4000}
	var ps []api.EntityID
	for i := range 10 {
		ps = append(ps, f.Caster(CasterSpec{At: api.Vec2{X: centre.X - 1000 + num.Millimetres(i*200), Y: num.Millimetres(i%3) * 500}}))
	}
	leaver := ps[0]
	commit := f.Now() + 600
	f.monsterCast(mob, field, ps[1])
	f.Advance(700) // committed at 600 ms
	if n := f.Stacks(leaver, "slow"); n != 1 {
		t.Fatalf("slow layers inside %d, want 1", n)
	}
	before := statOf(f.ent(leaver), attr.StatMoveSpeedBonus)
	if before != -1500 {
		t.Errorf("move speed bonus inside %d, want −1500", before)
	}
	f.Advance(1000) // first tick at +1 s
	f.Move(leaver, api.Vec2{X: 20_000})
	f.Advance(5000)
	if n := f.Stacks(leaver, "slow"); n != 0 {
		t.Errorf("slow kept after leaving: %d", n)
	}
	perTick := map[num.Millis]int{}
	leaverTicks := 0
	for _, h := range f.hits {
		if h.Source != api.EntityID(mob.ID) || h.Ref.Skill != field || h.At == commit {
			continue // the commit's own hit is not a field tick
		}
		perTick[h.At]++
		if h.Report.Target == leaver {
			leaverTicks++
		}
	}
	if len(perTick) != 5 {
		t.Errorf("%d ticks, want 5", len(perTick))
	}
	for at, n := range perTick {
		if n > 8 {
			t.Errorf("tick at %d hit %d targets, cap 8", at, n)
		}
	}
	if leaverTicks > 1 {
		t.Errorf("the leaver took %d ticks, want at most the one before leaving", leaverTicks)
	}
}

// Elites aggro at 12 m and chase 30 m from home (10 §4; monster_templates
// aggro_m, leash_m), normals 8 m and 20 m: the monster carries its own
// template's distances, which the AI's scan and prune use (ai tests). The
// fixture's straight pather does not walk monsters, so the chase itself
// is not run here.
func TestEliteDistances(t *testing.T) {
	f := New(t, Options{Seed: 1}).(*fixture)
	el := f.ent(f.Monster("m104", api.Vec2{}))
	nm := f.ent(f.Monster("m101", api.Vec2{Y: 200_000}))
	if el.Mob.Aggro != 12_000 || el.Mob.Leash != 30_000 || nm.Mob.Aggro != 8000 || nm.Mob.Leash != 20_000 {
		t.Fatalf("elite %d/%d normal %d/%d", el.Mob.Aggro, el.Mob.Leash, nm.Mob.Aggro, nm.Mob.Leash)
	}
}

// 迅捷 and 坚壳 (10 §6): move speed +15% and the basic attack interval
// −10%; DEF +20%: attribute sources of the affix provider.
func TestAffixSwiftAndHardShell(t *testing.T) {
	f := New(t, Options{Seed: 1}).(*fixture)
	plain := f.quiet("m106", api.Vec2{}, nil)
	swift := f.quiet("m106", api.Vec2{X: 50_000}, f.affix("swift"))
	shell := f.quiet("m106", api.Vec2{X: 100_000}, f.affix("hard_shell"))
	if got, want := swift.Speed(), plain.Speed()*11500/10000; got != want {
		t.Errorf("swift speed %d, want %d", got, want)
	}
	if got, want := swift.Combat.Interval, plain.Combat.Interval*9000/10000; got != want {
		t.Errorf("swift interval %d, want %d", got, want)
	}
	if got, want := statOf(shell, attr.StatDef), statOf(plain, attr.StatDef)*12000/10000; got != want {
		t.Errorf("hard shell DEF %d, want %d", got, want)
	}
	if statOf(shell, attr.StatHPMax) != statOf(plain, attr.StatHPMax) {
		t.Error("hard shell changed HP")
	}
}

// 回响 (10 §6): every third basic attack is followed, after the 0.6 s
// warning, by a 50% hit on everyone within 2 m (at most 8); the first two
// add nothing.
func TestAffixEcho(t *testing.T) {
	f := New(t, Options{Seed: 1}).(*fixture)
	mob := f.quiet("m106", api.Vec2{}, f.affix("echo"))
	a := f.Caster(CasterSpec{At: api.Vec2{X: 1500}})
	b := f.Caster(CasterSpec{At: api.Vec2{X: -1000, Y: 1000}})
	c := f.Caster(CasterSpec{At: api.Vec2{X: 3500}})
	var third num.Millis
	for i := range 3 {
		if i == 2 {
			third = f.Now()
		}
		f.monsterCast(mob, "n01_bite_m106", a)
		f.Advance(2000)
		if i < 2 && len(f.echoHits()) != 0 {
			t.Fatalf("an extra hit after basic attack %d", i+1)
		}
	}
	got := map[api.EntityID]bool{}
	for _, d := range f.echoHits() {
		got[api.EntityID(d.Target)] = true
		if d.Dot.Coefficient != 5000 {
			t.Errorf("echo coefficient %d, want 5000", d.Dot.Coefficient)
		}
		// commit at +350 ms, the warning 600 ms after it
		if at := d.Dot.AppliedAt + d.Dot.Interval - third; at < 350+600 || at >= 350+600+50 {
			t.Errorf("echo lands at +%d ms, want 0.6 s after the third commit", at)
		}
	}
	if !got[a] || !got[b] || got[c] || len(got) != 2 {
		t.Fatalf("echo hit %v, want the two players within 2 m", got)
	}
}

// echoHits are the details of the echo's area hits.
func (f *fixture) echoHits() []detailView {
	return f.areaHits("affix:echo")
}

type detailView struct {
	Target entity.ID
	Dot    struct {
		Coefficient         num.RatioFP
		AppliedAt, Interval num.Millis
	}
	HP int64
	At num.Millis // the tick it landed
}

func (f *fixture) areaHits(id string) []detailView {
	var out []detailView
	for i, d := range f.details {
		if d.Periodic && d.Dot.StatusID == id {
			v := detailView{Target: d.Target, HP: d.Applied.HPDamage, At: f.hits[i].At}
			v.Dot.Coefficient, v.Dot.AppliedAt, v.Dot.Interval = d.Dot.Coefficient, d.Dot.AppliedAt, d.Dot.Interval
			out = append(out, v)
		}
	}
	return out
}

// 吸灵 (10 §6): a hit lowers the target's healing by 10% for 3 s (ANTI_HEAL
// +10%: heals are multiplied by 1 − ANTI_HEAL),
// one layer however often it lands (the configured effects row matches
// the affix's numbers).
func TestAffixSiphon(t *testing.T) {
	f := New(t, Options{Seed: 1}).(*fixture)
	sip := f.affix("siphon")
	m, _ := sip.Mod(affix.OnHitStatus)
	d, ok := f.book.Effect(m.Effect)
	if !ok || d.StatID != string(m.Stat) || d.Flat != m.ValueBPS || d.Duration != m.Duration {
		t.Fatalf("effects row %+v does not match the affix %+v", d, m)
	}
	mob := f.quiet("m106", api.Vec2{}, sip)
	a := f.Caster(CasterSpec{At: api.Vec2{X: 1500}})
	base := statOf(f.ent(a), attr.StatAntiHeal)
	f.monsterCast(mob, "n01_bite_m106", a)
	f.Advance(400) // committed at 350 ms
	hit := f.Now() - 50
	exp, ok := statusExpiry(f.ent(a), "anti_heal")
	if !ok || exp-hit != 3000 {
		t.Fatalf("anti-heal until %d (hit %d)", exp, hit)
	}
	f.Advance(50)
	if got := statOf(f.ent(a), attr.StatAntiHeal); got != base+1000 {
		t.Errorf("anti-heal %d, want %d", got, base+1000)
	}
	f.Advance(2000)
	f.monsterCast(mob, "n01_bite_m106", a)
	f.Advance(400)
	if n := f.Stacks(a, "anti_heal"); n != 1 {
		t.Errorf("anti-heal layers %d after a second hit, want 1", n)
	}
	if exp2, _ := statusExpiry(f.ent(a), "anti_heal"); exp2 <= exp {
		t.Errorf("second hit did not refresh: %d → %d", exp, exp2)
	}
	f.Advance(3100)
	if f.Stacks(a, "anti_heal") != 0 || statOf(f.ent(a), attr.StatAntiHeal) != base {
		t.Error("anti-heal outlived its 3 s")
	}
}

// 裂地 (10 §6): one second after the rare dies, a 100% hit on everyone
// within 2 m of where it died.
func TestAffixRift(t *testing.T) {
	f := New(t, Options{Seed: 1}).(*fixture)
	mob := f.quiet("m106", api.Vec2{}, f.affix("rift"))
	a := f.Caster(CasterSpec{At: api.Vec2{X: 1500}})
	b := f.Caster(CasterSpec{At: api.Vec2{Y: -1500}})
	c := f.Caster(CasterSpec{At: api.Vec2{X: 3000}})
	mob.Combat.HP = 1
	f.Cast(a, f.ent(a).Skills.Basic, Aim{Target: api.EntityID(mob.ID)})
	var died num.Millis
	for range 40 {
		f.Advance(50)
		if _, ok := f.sc.Entities().Get(mob.ID); !ok && died == 0 {
			died = f.Now()
		}
	}
	if died == 0 {
		t.Fatal("the rare did not die")
	}
	got := map[api.EntityID]bool{}
	for _, d := range f.areaHits("affix:rift") {
		got[api.EntityID(d.Target)] = true
		if d.Dot.Coefficient != 10_000 {
			t.Errorf("rift coefficient %d, want 10000", d.Dot.Coefficient)
		}
		if at := d.Dot.AppliedAt + d.Dot.Interval - died; at != 1000 {
			t.Errorf("rift lands %d ms after the death, want 1000", at)
		}
	}
	if !got[a] || !got[b] || got[c] || len(got) != 2 {
		t.Fatalf("rift hit %v, want the two players within 2 m", got)
	}
}

// 共生 (10 §6): each same-affix unit within 10 m gives 10% damage
// reduction, at most 20%; other monsters do not count, and leaving the
// range takes it away.
func TestAffixSymbiosis(t *testing.T) {
	f := New(t, Options{Seed: 1}).(*fixture)
	sym := f.affix("symbiosis")
	l := f.quiet("m106", api.Vec2{}, sym)
	m := f.quiet("m106", api.Vec2{X: 6000}, sym)
	r := f.quiet("m106", api.Vec2{X: 13_000}, sym)
	f.quiet("m106", api.Vec2{X: 3000, Y: 1000}, f.affix("swift"))
	f.quiet("m101", api.Vec2{X: 9000, Y: 1000}, nil)
	f.Advance(100)
	dr := func(e *entity.Entity) int64 { return statOf(e, attr.StatDamageReduction) }
	if dr(l) != 1000 || dr(m) != 2000 || dr(r) != 1000 {
		t.Fatalf("reduction %d/%d/%d, want 1000/2000/1000", dr(l), dr(m), dr(r))
	}
	f.Move(api.EntityID(r.ID), api.Vec2{X: 40_000})
	f.Advance(100)
	if dr(l) != 1000 || dr(m) != 1000 || dr(r) != 0 {
		t.Fatalf("after one left: %d/%d/%d, want 1000/1000/0", dr(l), dr(m), dr(r))
	}
}
