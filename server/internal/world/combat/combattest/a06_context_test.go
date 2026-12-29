package combattest

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// P2-A06 context capabilities for the F-line 体修 modules (P2-F02), each
// through api.Context and the three ways an effect may affect settlement
// (combat-and-items.md rule D3): a damage-reduction buff and a block rate
// are attribute sources (way 1); damage sharing is the pipeline's transfer
// step fed by a status (way 3); the take-hit timing is a trigger timing
// (way 2); knockback is a control status (way 3). No module sets a number.

// applier is a test module: OnCommit lands row on the caster (self), or
// OnHit lands it on each target after the generic settlement.
type applier struct {
	api.BaseSkill
	row    api.EffectID
	target bool
}

func (a applier) OnCommit(ctx api.Context, c api.Cast) error {
	if a.target {
		return nil
	}
	return ctx.ApplyEffect(api.EffectSpec{Target: c.Caster, Effect: a.row})
}

func (a applier) OnHit(ctx api.Context, c api.Cast, tgt api.EntityID) error {
	if _, err := ctx.SettleDefault(tgt); err != nil {
		return err
	}
	if !a.target {
		return nil
	}
	return ctx.ApplyEffect(api.EffectSpec{Target: tgt, Effect: a.row})
}

func applierFixture(t *testing.T, key api.BehaviorID, a applier, skill api.SkillID, extra ...map[string]any) *fixture {
	t.Helper()
	reg := api.NewRegistry()
	if err := reg.RegisterSkill(key, a); err != nil {
		t.Fatal(err)
	}
	return New(t, Options{Registry: reg, Behaviors: map[api.SkillID]api.BehaviorID{skill: key}, Effects: extra}).(*fixture)
}

// 金身诀's damage reduction (zyw_a2_guard: BUFF_STAT DAMAGE_REDUCTION
// 2500) applied through the context is a combat-layer source of the
// holder; a self-cast outside player combat counts in full, inside player
// combat at the PVP self-effect scale (04 §6.2: PVP 12.5%; 05 §6.5,
// DEC-2026-073: the caster's own state decides). A hit on the holder
// settles with it (AssertFormula).
func TestA06DamageReductionBuff(t *testing.T) {
	f := applierFixture(t, "a06_guard", applier{row: "zyw_a2_guard"}, "qmj_a0")
	me := f.Caster(CasterSpec{Class: "qmj", Node: 5})
	pvp := f.Caster(CasterSpec{Class: "qmj", Node: 5, At: api.Vec2{Y: 50_000}})
	m := f.quiet("m101", api.Vec2{X: 1500}, nil)
	d := f.Dummy(DummySpec{HPMax: 1_000_000, At: api.Vec2{X: 1500, Y: 50_000}})
	d0 := f.Dummy(DummySpec{HPMax: 1_000_000, At: api.Vec2{X: -1500}})
	base := f.Stat(me, attr.StatDamageReduction)
	f.Cast(me, "qmj_a0", Aim{Target: d0})
	st := &f.ent(pvp).Combat.State
	st.Active, st.PVP, st.Until = true, true, 60_000
	f.Cast(pvp, "qmj_a0", Aim{Target: d})
	f.Advance(200) // committed at 100; the panel is recomputed at the next movement phase
	if got := f.Stat(me, attr.StatDamageReduction) - base; got != 2500 {
		t.Fatalf("damage reduction +%d, want +2500", got)
	}
	if got := f.Stat(pvp, attr.StatDamageReduction) - base; got != 1250 {
		t.Fatalf("damage reduction in player combat +%d, want +1250 (PVP 50%%)", got)
	}
	n := len(f.hits)
	f.monsterCast(m, "n01_bite", me)
	f.Advance(500)
	var bite *Hit
	for i := n; i < len(f.hits); i++ {
		if f.hits[i].Source == api.EntityID(m.ID) {
			bite = &f.hits[i]
		}
	}
	if bite == nil {
		t.Fatalf("no bite: %+v", f.hits[n:])
	}
	if dr, _ := f.details[bite.idx].In.Target.Get(attr.StatDamageReduction); dr != base+2500 {
		t.Fatalf("bite settled with damage reduction %d, want %d", dr, base+2500)
	}
	f.AssertFormula(*bite)
	f.Advance(3000) // the 3 s buff ends: the source goes
	if got := f.Stat(me, attr.StatDamageReduction); got != base {
		t.Fatalf("damage reduction %d after expiry, want %d", got, base)
	}
}

// 不动壁's block rate (zyw_j1_block: BLOCK_CHANCE 2500) is a source of the
// holder; the pipeline's block step rolls it on blockable direct hits only
// (05 §4.3): a basic attack can be blocked, a damage-over-time tick never.
func TestA06BlockOnlyBlockableDirectHits(t *testing.T) {
	f := applierFixture(t, "a06_block", applier{row: "zyw_j1_block", target: true}, "qmj_a0")
	me := f.Caster(CasterSpec{Class: "qmj", Node: 5})
	d := f.Dummy(DummySpec{HPMax: 1 << 40, At: api.Vec2{X: 1500}})
	f.ApplyEffect(me, d, "bcd_du_lianqi") // poison over time: 6 ticks
	var blocked, direct int
	for range 24 {
		f.Cast(me, "qmj_a0", Aim{Target: d})
		f.Advance(1000)
	}
	if got := f.Stat(d, attr.StatBlockChance); got <= 0 {
		t.Fatalf("block chance %d on the holder", got)
	}
	ticks := 0
	for _, h := range f.hits {
		switch {
		case f.details[h.idx].Periodic:
			ticks++
			if h.Report.Hit.Blocked {
				t.Fatalf("a damage-over-time tick was blocked: %+v", h.Report.Hit)
			}
		case h.Ref.Skill == "qmj_a0":
			direct++
			if h.Report.Hit.Blocked {
				blocked++
				f.AssertFormula(h)
			}
		}
	}
	if ticks == 0 || direct < 20 || blocked == 0 {
		t.Fatalf("ticks %d, direct hits %d, blocked %d", ticks, direct, blocked)
	}
}

// shareSetup: guard protects ward (承山护 zyw_j2_share: TRANSFER 2500 bps
// on ward from guard); a quiet monster bites ward.
func shareSetup(t *testing.T) (f *fixture, guard, ward api.EntityID, bite func() []Hit) {
	f = New(t, Options{}).(*fixture)
	guard = f.Caster(CasterSpec{Class: "zyw", Node: 8, Skills: []api.SkillID{"zyw_j2"}, At: api.Vec2{X: -2000}})
	ward = f.Caster(CasterSpec{Class: "qmj", Node: 5})
	m := f.quiet("m101", api.Vec2{X: 1500}, nil)
	f.Cast(guard, "zyw_j2", Aim{Target: ward}) // 承山护 on ward (ALLY target)
	f.Advance(500)
	if f.Stacks(ward, "buff_stat") == 0 {
		t.Fatalf("no sharing on the ward: %+v", f.ent(ward).Combat.Effects)
	}
	bite = func() []Hit {
		n := len(f.hits)
		f.monsterCast(m, "n01_bite", ward)
		f.Advance(1000)
		return append([]Hit(nil), f.hits[n:]...)
	}
	return f, guard, ward, bite
}

// Damage sharing: the ward keeps 75% of the bite's final damage, the
// guard takes floor(25%) as a transferred hit (no block, no crit); damage
// transferred to the guard is not transferred again even when the ward
// protects the guard in turn (04 §6.2 承山护).
func TestA06DamageSharing(t *testing.T) {
	f, guard, ward, bite := shareSetup(t)
	f.ApplyEffect(ward, guard, "zyw_j2_share") // ward protects guard too
	hs := bite()
	if len(hs) != 2 {
		t.Fatalf("hits %+v, want the bite and one transfer", hs)
	}
	w, g := hs[0].Report, hs[1].Report
	moved := w.Hit.Final * 2500 / 10000
	if w.Target != ward || w.Applied.Transferred != moved || w.Applied.HPDamage+w.Applied.Shielded != w.Hit.Final-moved {
		t.Fatalf("ward hit %+v", w.Applied)
	}
	if g.Target != guard || !f.details[hs[1].idx].Transfer || g.Applied.HPDamage != moved || g.Applied.Transferred != 0 || g.Hit.Blocked {
		t.Fatalf("guard hit %+v (transfer %v)", g, f.details[hs[1].idx].Transfer)
	}
	if moved == 0 {
		t.Fatal("nothing transferred")
	}
}

// Beyond the sharing skill's range (承山护 range_m 6) the sharing breaks:
// the ward takes the whole hit and its TRANSFER instance ends (超距中断).
func TestA06DamageSharingBreaksOutOfRange(t *testing.T) {
	f, guard, ward, bite := shareSetup(t)
	f.Move(guard, api.Vec2{X: -7000})
	hs := bite()
	if len(hs) != 1 || hs[0].Report.Applied.Transferred != 0 {
		t.Fatalf("hits %+v, want the whole bite on the ward", hs)
	}
	for _, x := range f.ent(ward).Combat.Effects {
		if x.Effect == "zyw_j2_share" {
			t.Fatal("the out-of-range sharing was kept")
		}
	}
}

// takeHitProbe records the take-hit timing.
type takeHitProbe struct {
	api.BaseEffect
	evs *[]api.HitEvent
	hps *[]int64
}

func (p takeHitProbe) OnTakeHit(ctx api.Context, _ api.EffectInstance, ev api.HitEvent) error {
	*p.evs = append(*p.evs, ev)
	hp, maxHP, ok := ctx.HP(ctx.Self())
	if !ok || maxHP <= 0 {
		*p.hps = append(*p.hps, -1)
		return nil
	}
	*p.hps = append(*p.hps, hp)
	return nil
}

// The take-hit timing (way 2) hands the holder's handler what it took:
// effective HP damage, shield absorption, block, the final damage; the
// context reads its HP and max HP (金刚诀炼气: one hit above 8% of max HP).
func TestA06TakeHitTiming(t *testing.T) {
	var evs []api.HitEvent
	var hps []int64
	reg := api.NewRegistry()
	if err := reg.RegisterEffect("a06_probe", takeHitProbe{evs: &evs, hps: &hps}); err != nil {
		t.Fatal(err)
	}
	f := New(t, Options{Registry: reg, Effects: []map[string]any{
		{"id": "a06_probe", "effect_id": "a06_probe", "effect_kind": "TAG", "handler_id": "a06_probe", "duration_ms": int64(600_000),
			"trigger": map[string]any{"event": "TAKE_HIT"}},
	}}).(*fixture)
	me := f.Caster(CasterSpec{Class: "zyw", Node: 5})
	m := f.quiet("m101", api.Vec2{X: 1500}, nil)
	f.ApplyEffect(me, me, "a06_probe")
	f.ApplyEffect(me, me, "zyw_j1_shield")
	f.monsterCast(m, "n01_bite", me)
	f.Advance(1000)
	if len(evs) != 1 {
		t.Fatalf("take-hit calls %+v", evs)
	}
	ev, h := evs[0], f.hits[len(f.hits)-1].Report
	if ev.Attacker != api.EntityID(m.ID) || ev.Target != me || ev.HPDamage != h.Applied.HPDamage || ev.Shielded != h.Applied.Shielded ||
		ev.Final != h.Hit.Final || ev.Blocked != h.Hit.Blocked || ev.Shielded == 0 {
		t.Fatalf("event %+v, hit %+v", ev, h.Applied)
	}
	if hps[0] != f.HP(me) {
		t.Fatalf("context HP %d, entity HP %d", hps[0], f.HP(me))
	}
}

// Knockback through the context is a KNOCKBACK control row (震脉反击
// zyw_x2_knockback): the control pipeline pushes the target 1.5 m (the
// dictionary default) away from the module's caster, stops at a wall, and
// lands once per window (05 §7.0.1).
func TestA06KnockbackThroughContext(t *testing.T) {
	cases := []struct {
		name    string
		terrain *Terrain
		maxX    int64
	}{
		{"open ground", nil, 3000},
		{"wall", &Terrain{Walls: [][]api.Vec2{box(2500, -5000, 3000, 5000)}}, 2500},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reg := api.NewRegistry()
			if err := reg.RegisterSkill("a06_knock", applier{row: "zyw_x2_knockback", target: true}); err != nil {
				t.Fatal(err)
			}
			f := New(t, Options{Registry: reg, Terrain: tc.terrain, Behaviors: map[api.SkillID]api.BehaviorID{"qmj_a0": "a06_knock"}})
			me := f.Caster(CasterSpec{Class: "qmj", Node: 5})
			d := f.Dummy(DummySpec{HPMax: 1_000_000, At: api.Vec2{X: 1500}})
			f.Cast(me, "qmj_a0", Aim{Target: d})
			f.Advance(1000)
			p := f.Position(d)
			if int64(p.X) <= 1500 || int64(p.X) > tc.maxX {
				t.Fatalf("knocked to %+v, want 1500 < x ≤ %d", p, tc.maxX)
			}
			if tc.terrain == nil {
				f.AssertPosition(d, api.Vec2{X: 3000}, 1)
				f.Move(d, api.Vec2{X: 1500})
				f.Cast(me, "qmj_a0", Aim{Target: d})
				f.Advance(900)
				f.AssertPosition(d, api.Vec2{X: 1500}, 0) // within the once-per-window time
			}
		})
	}
}
