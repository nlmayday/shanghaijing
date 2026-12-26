package scene_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/death"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

const eventHeal = "combat.heal.applied"

// healRow is an effects row of the heal tests.
func healRow(id, kind string, cols map[string]any) map[string]any {
	r := map[string]any{"id": id, "effect_id": id, "effect_kind": kind, "can_crit": false}
	for k, v := range cols {
		r[k] = v
	}
	return r
}

var healRows = []map[string]any{
	healRow("t_heal", "HEAL", map[string]any{"coefficient_fp": int64(20_000), "flat_value": int64(100)}),
	healRow("t_heal20", "HEAL", map[string]any{"max_hp_ratio_bps": int64(2000)}),
	healRow("t_heal15", "HEAL", map[string]any{"max_hp_ratio_bps": int64(1500)}),
	healRow("t_heal_all", "HEAL", map[string]any{"max_hp_ratio_bps": int64(10_000)}),
	healRow("t_shield12", "SHIELD", map[string]any{"max_hp_ratio_bps": int64(1200), "duration_ms": int64(10_000)}),
}

// healRig is a cast rig whose combat parameters mod changes (the test
// scene fixture) and whose book has the heal test rows: the swordsman
// (average attack 100) heals the onlooker player (max HP 10 000); the
// dummy bites like newDeathRig's.
func healRig(t testing.TB, mod func(*combat.Params)) (*castRig, *[]resolve.Detail) {
	t.Helper()
	return healRigWith(t, mod, nil)
}

// healRigWith is healRig with extra scene configuration (asset gateway,
// item use rules).
func healRigWith(t testing.TB, mod func(*combat.Params), extra func(*scene.Config)) (*castRig, *[]resolve.Detail) {
	t.Helper()
	return healRigCols(t, mod, nil, extra)
}

// healRigCols is healRigWith with skills columns overridden by row ID (the
// contracts are bound again from the overridden rows).
func healRigCols(t testing.TB, mod func(*combat.Params), cols map[string]map[string]any, extra func(*scene.Config)) (*castRig, *[]resolve.Detail) {
	t.Helper()
	return healRigOn(t, respawnFlat{spots: []mapdata.Spot{nearSpot}}, mod, cols, extra)
}

// healRigOn is healRigCols over terrain terr (a real map for sight lines).
func healRigOn(t testing.TB, terr move.Terrain, mod func(*combat.Params), cols map[string]map[string]any, extra func(*scene.Config)) (*castRig, *[]resolve.Detail) {
	t.Helper()
	_, b, kit := combatKit(t)
	src := overlaySource{Source: formalCombat.snap, effects: healRows, skillCols: cols}
	if cols != nil {
		b = bind.Bind(src)
		var err error
		if kit, _, err = bind.Timeline(src, b); err != nil {
			t.Fatal(err)
		}
	}
	p := b.Combat.Params
	p.Scenes = append([]combat.SceneModifier(nil), p.Scenes...)
	if mod != nil {
		mod(&p)
	}
	b.Combat.Params = p
	bk, err := cast.NewBook(src, b, kit)
	if err != nil {
		t.Fatal(err)
	}
	res, err := resolve.New(resolve.Config{Combat: p, Attr: b.Attr.Params})
	if err != nil {
		t.Fatal(err)
	}
	log := &[]resolve.Detail{}
	rules := testSession
	cfg := scene.Config{MapID: "w01",
		Skills: cast.New(bk, cast.Config{}), Resolver: res, Session: &rules, Respawn: &death.Rules{Restore: 5000},
		DamageLog: func(d *resolve.Detail) { *log = append(*log, d.Clone()) }}
	if extra != nil {
		extra(&cfg)
	}
	r := newCastRigOn(t, terr, cast.Config{}, cfg)
	r.dummy.Template = "m101"
	for _, e := range []*entity.Entity{r.pl, r.dummy, r.peer} {
		setStat(e, attr.StatAtkMin, 100)
		setStat(e, attr.StatAtkMax, 100)
		setStat(e, attr.StatCritMult, 15000)
		e.Attrs.SetAnchors(attr.NodeAnchors{K: 100})
	}
	setStat(r.peer, attr.StatHPMax, 10_000)
	r.peer.Combat.HP = 10_000
	return r, log
}

// sceneRow sets a field of the scene modifier row of s.
func sceneRow(p *combat.Params, s combat.SceneType, f func(*combat.SceneModifier)) {
	for i := range p.Scenes {
		if p.Scenes[i].Scene == s {
			f(&p.Scenes[i])
		}
	}
}

func (r *castRig) now() zone.Tick { return zone.Tick{Seq: r.n, At: r.at()} }

func (r *castRig) apply(t testing.TB, src, tgt *entity.Entity, effect string) {
	t.Helper()
	if err := r.sc.ApplyEffect(r.now(), src, tgt, effect); err != nil {
		t.Fatalf("apply %s: %v", effect, err)
	}
}

func intField(ev telemetry.Event, key string) int64 { return field(ev, key).Int }

// TC-HEAL-001 on the runtime path: average attack 100, coefficient 2,
// flat 100, heal bonus 20%, heal received 10%, anti-heal 40%, PVP heal
// coefficient 0.7 (fixture): theoretical 166.32; the target misses 100 HP
// and gets 100. combat.heal.applied records raw, effective, overheal and
// the budget's cut.
func TestHealTCHEAL001(t *testing.T) {
	r, _ := healRig(t, func(p *combat.Params) {
		sceneRow(p, combat.ScenePVP, func(s *combat.SceneModifier) { s.Heal = 7000 })
	})
	setStat(r.pl, attr.StatHealBonus, 2000)
	setStat(r.peer, attr.StatHealReceived, 1000)
	setStat(r.peer, attr.StatAntiHeal, 4000)
	r.peer.Combat.State = entity.CombatState{Active: true, PVP: true, Since: r.at(), Last: r.at()}
	r.peer.Combat.HP = 9_900
	r.apply(t, r.pl, r.peer, "t_heal")
	evs := r.ev.named(eventHeal)
	if r.peer.Combat.HP != 10_000 || len(evs) != 1 {
		t.Fatalf("HP %d, heal events %d", r.peer.Combat.HP, len(evs))
	}
	ev := evs[0]
	if intField(ev, "raw") != 166 || intField(ev, "effective") != 100 || intField(ev, "overheal") != 66 || intField(ev, "budget_clipped") != 0 {
		t.Fatalf("heal event %+v", ev.Fields)
	}
}

// TC-REC-001: within one five-second window 20% then 15% of max HP; with a
// 30% window cap (fixture) the second gives 10%. After the window the
// budget is back.
func TestRecoveryBudgetTCREC001(t *testing.T) {
	r, _ := healRig(t, func(p *combat.Params) {
		sceneRow(p, combat.ScenePVE, func(s *combat.SceneModifier) { s.RecoveryCap = 3000 })
	})
	r.peer.Combat.HP = 1000
	r.apply(t, r.pl, r.peer, "t_heal20")
	r.ticks(20)
	r.apply(t, r.pl, r.peer, "t_heal15")
	if r.peer.Combat.HP != 1000+2000+1000 {
		t.Fatalf("HP %d, want 4000 (second heal cut to 10%%)", r.peer.Combat.HP)
	}
	if evs := r.ev.named(eventHeal); intField(evs[1], "budget_clipped") != 500 {
		t.Fatalf("second heal %+v", evs[1].Fields)
	}
	r.ticks(120) // six seconds
	r.apply(t, r.pl, r.peer, "t_heal15")
	if r.peer.Combat.HP != 5500 {
		t.Fatalf("HP %d after the window, want 5500", r.peer.Combat.HP)
	}
}

// The ordinary field scene reads its heal coefficient and recovery cap
// from combat_rules.scene_modifiers (PVE row).
func TestHealSceneFromConfig(t *testing.T) {
	r, _ := healRig(t, nil)
	_, b, _ := combatKit(t)
	var pve combat.SceneModifier
	for _, s := range b.Combat.Params.Scenes {
		if s.Scene == combat.ScenePVE {
			pve = s
		}
	}
	r.peer.Combat.HP = 1
	r.apply(t, r.pl, r.peer, "t_heal_all")
	limit, _ := pve.RecoveryCap.Apply(10_000, num.Floor)
	raw := intField(r.ev.named(eventHeal)[0], "raw")
	want, _ := num.FloorFloat(10_000 * pve.Heal.Float64())
	if r.peer.Combat.HP != 1+limit || raw != want {
		t.Fatalf("HP %d raw %d, want %d and %d (PVE heal %d, cap %d)", r.peer.Combat.HP, raw, 1+limit, want, pve.Heal, pve.RecoveryCap)
	}
}

// Overhealing makes no shield and no credit; heals never crit.
func TestOverhealNoShieldNoCrit(t *testing.T) {
	r, _ := healRig(t, nil)
	setStat(r.pl, attr.StatCritChance, 10_000)
	r.apply(t, r.pl, r.peer, "t_heal")
	ev := r.ev.named(eventHeal)[0]
	if r.peer.Combat.HP != 10_000 || len(r.peer.Combat.Shields) != 0 || intField(ev, "effective") != 0 ||
		intField(ev, "raw") != 300 || intField(ev, "overheal") != 300 {
		t.Fatalf("HP %d shields %v event %+v", r.peer.Combat.HP, r.peer.Combat.Shields, ev.Fields)
	}
}

// Area heals from several casters within one second: the 5th caster's
// heal is at 70% (formal aoe_falloff), then the budget applies.
func TestAreaHealFalloff(t *testing.T) {
	r, _ := healRig(t, nil)
	r.peer.Combat.HP = 1
	var got []int64
	for i := range 5 {
		c := r.pl
		if i > 0 {
			var err error
			c, err = r.sc.Entities().Add(entity.Entity{Kind: entity.Monster, Alive: true, Move: r.pl.Move})
			if err != nil {
				t.Fatal(err)
			}
			setStat(c, attr.StatAtkMin, 100)
			setStat(c, attr.StatAtkMax, 100)
		}
		res, err := r.sc.HealForTest(r.now(), c, r.peer, "t_heal", true)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, res.Effective)
	}
	if got[0] != 300 || got[3] != 300 || got[4] != 210 {
		t.Fatalf("area heals %v, want 300 ×4 then 210", got)
	}
}

// TC-SHIELD-001: with a 35% shield of another kind, a 12% shield adds 5%
// (total capacity 40%).
func TestShieldCapacityTCSHIELD001(t *testing.T) {
	r, _ := healRig(t, nil)
	r.peer.Combat.Shields = []combat.Shield{{ID: "o", Kind: "other", Remaining: 3500, ExpiresAt: 1 << 40}}
	r.apply(t, r.pl, r.peer, "t_shield12")
	if len(r.peer.Combat.Shields) != 2 || r.peer.Combat.Shields[1].Remaining != 500 {
		t.Fatalf("shields %+v, want the new one at 500", r.peer.Combat.Shields)
	}
}

// The same kind keeps the higher remaining value; damage takes the
// shield that expires first.
func TestShieldSameKindAndExpiryOrder(t *testing.T) {
	r, _ := healRig(t, nil)
	r.peer.Combat.Shields = []combat.Shield{{ID: "k", Kind: "t_shield12", Remaining: 3000, ExpiresAt: 1 << 40}}
	r.apply(t, r.pl, r.peer, "t_shield12")
	if len(r.peer.Combat.Shields) != 1 || r.peer.Combat.Shields[0].Remaining != 3000 {
		t.Fatalf("same kind: %+v", r.peer.Combat.Shields)
	}
	r.pl.Combat.Shields = []combat.Shield{{ID: "late", Kind: "a", Remaining: 50_000, ExpiresAt: 900_000},
		{ID: "early", Kind: "b", Remaining: 50_000, ExpiresAt: 800_000}}
	if r.sc.Cast(r.dummy, "n01_bite", r.pl.ID) != 0 {
		t.Fatal("dummy could not bite")
	}
	r.ticks(8)
	for _, s := range r.pl.Combat.Shields {
		if s.ID == "late" && s.Remaining != 50_000 || s.ID == "early" && s.Remaining == 50_000 {
			t.Fatalf("shields after a bite %+v: the early one must absorb", r.pl.Combat.Shields)
		}
	}
}

// TC-LS-001 on the runtime path: the shield-absorbed part draws no
// lifesteal; basic lifesteal 10% at efficiency 0.5 (fixture) heals
// floor(HP lost × 5%).
func TestLifestealTCLS001(t *testing.T) {
	r, log := healRig(t, func(p *combat.Params) {
		sceneRow(p, combat.ScenePVE, func(s *combat.SceneModifier) { s.Lifesteal = 5000 })
	})
	setStat(r.pl, attr.StatBasicLifesteal, 1000)
	setStat(r.pl, attr.StatAtkMin, 1000)
	setStat(r.pl, attr.StatAtkMax, 1000)
	r.pl.Combat.HP = 100
	r.dummy.Combat.Shields = []combat.Shield{{ID: "s", Kind: "k", Remaining: 20, ExpiresAt: 1 << 40}}
	r.tick(r.submit("qmj_a0", r.dummy.ID))
	r.ticks(12)
	if len(*log) != 1 {
		t.Fatalf("%d hits", len(*log))
	}
	d := (*log)[0]
	want := d.Applied.HPDamage * 1000 / 10_000 / 2
	if d.Applied.Shielded != 20 || want <= 0 || r.pl.Combat.HP != 100+want {
		t.Fatalf("lifesteal: shielded %d, HP loss %d, attacker HP %d, want +%d", d.Applied.Shielded, d.Applied.HPDamage, r.pl.Combat.HP, want)
	}
	if ev := r.ev.named(eventHeal); len(ev) != 1 || intField(ev[0], "effective") != want {
		t.Fatalf("lifesteal heal events %+v", ev)
	}
}

// ISS-272③: skill lifesteal needs skills.lifesteal_authorized; 斩风
// (qmj_a1) draws skill lifesteal only when its row is authorised.
func TestSkillLifestealNeedsAuthorization(t *testing.T) {
	for _, authorised := range []bool{false, true} {
		var cols map[string]map[string]any
		if authorised {
			cols = map[string]map[string]any{"qmj_a1": {"lifesteal_authorized": true}}
		}
		r, log := healRigCols(t, func(p *combat.Params) {
			sceneRow(p, combat.ScenePVE, func(s *combat.SceneModifier) { s.Lifesteal = 10_000 })
		}, cols, nil)
		setStat(r.pl, attr.StatSkillLifesteal, 1000)
		r.pl.Combat.HP = 100
		r.tick(r.cast("qmj_a1", 0, 0))
		r.ticks(12)
		if len(*log) == 0 || (*log)[0].Applied.HPDamage <= 0 {
			t.Fatalf("authorised %v: 斩风 hit nothing (%d hits)", authorised, len(*log))
		}
		want := int64(100)
		if authorised {
			want += (*log)[0].Applied.HPDamage * 1000 / 10_000
		}
		if r.pl.Combat.HP != want {
			t.Fatalf("authorised %v: caster HP %d, want %d", authorised, r.pl.Combat.HP, want)
		}
	}
}

// ISS-272③: monster skills and monster basic attacks never draw
// lifesteal, whatever the monster's stats or the row's authorisation.
func TestMonsterNoLifesteal(t *testing.T) {
	r, log := healRigCols(t, func(p *combat.Params) {
		sceneRow(p, combat.ScenePVE, func(s *combat.SceneModifier) { s.Lifesteal = 10_000 })
	}, map[string]map[string]any{"n01_bite": {"lifesteal_authorized": true}}, nil)
	setStat(r.dummy, attr.StatSkillLifesteal, 5000)
	setStat(r.dummy, attr.StatBasicLifesteal, 5000)
	setStat(r.dummy, attr.StatHPMax, 10_000)
	r.dummy.Combat.HP = 10
	if r.sc.Cast(r.dummy, "n01_bite", r.pl.ID) != 0 {
		t.Fatal("dummy could not bite")
	}
	r.ticks(8)
	if len(*log) == 0 || (*log)[0].Applied.HPDamage <= 0 {
		t.Fatalf("the bite hit nothing (%d hits)", len(*log))
	}
	if r.dummy.Combat.HP != 10 {
		t.Fatalf("monster drew lifesteal: HP 10 → %d", r.dummy.Combat.HP)
	}
}

// 归血散 on the runtime path: 3% of max HP a second for five seconds
// through PotionTickAt and PotionGrant, every tick spending the
// five-second budget (fixture cap 10%: the fourth tick is cut).
func TestPotionHPRegenSpendsBudget(t *testing.T) {
	r, _ := healRig(t, func(p *combat.Params) {
		sceneRow(p, combat.ScenePVE, func(s *combat.SceneModifier) { s.RecoveryCap = 1000 })
	})
	r.peer.Combat.HP = 1000
	r.apply(t, r.peer, r.peer, "potion_hp_regen")
	r.ticks(110)
	if r.peer.Combat.HP != 2000 {
		t.Fatalf("HP %d, want 2000 (3 ticks of 300, then 100 of the 10%% budget)", r.peer.Combat.HP)
	}
	if n := len(r.ev.named(eventHeal)); n != 5 {
		t.Fatalf("%d heal events, want 5 ticks", n)
	}
}

// 回灵散: 4% of max MP a second, ticks summing to floor(total), not
// spending the HP budget.
func TestPotionMPRegenNoBudget(t *testing.T) {
	r, _ := healRig(t, func(p *combat.Params) {
		sceneRow(p, combat.ScenePVE, func(s *combat.SceneModifier) { s.RecoveryCap = 1 })
	})
	r.peer.Combat.MP = 0 // max 90: 3.6 a tick, 18 in all
	r.apply(t, r.peer, r.peer, "potion_mp_regen")
	r.ticks(20)
	if r.peer.Combat.MP != 3 {
		t.Fatalf("MP %d after one second, want 3", r.peer.Combat.MP)
	}
	r.ticks(100)
	if r.peer.Combat.MP != 18 {
		t.Fatalf("MP %d, want 18", r.peer.Combat.MP)
	}
}

// After an interruption or death the remaining ticks are void.
func TestPotionInterruptAndDeathVoidTicks(t *testing.T) {
	r, _ := healRig(t, nil)
	r.peer.Combat.HP = 1000
	r.apply(t, r.peer, r.peer, "potion_hp_regen")
	r.ticks(40)
	if !r.sc.EndEffect(r.now(), r.peer, "potion_hp_regen", r.peer.ID, api.EndRemoved) {
		t.Fatal("nothing to interrupt")
	}
	r.ticks(100)
	if r.peer.Combat.HP != 1600 {
		t.Fatalf("HP %d, want 1600 (two ticks, then void)", r.peer.Combat.HP)
	}
	r.pl.Combat.HP = 50
	r.apply(t, r.pl, r.pl, "potion_hp_regen")
	r.killPlayer(t)
	if len(r.pl.Combat.Effects) != 0 || r.pl.Combat.HP != 0 {
		t.Fatalf("after death: effects %+v HP %d", r.pl.Combat.Effects, r.pl.Combat.HP)
	}
}

// Content heals through api.Context.Heal on the same path.
func TestContextHeal(t *testing.T) {
	var rep api.HealReport
	var err error
	r := capabilityRig(t, behaveOpts{effects: healRows}, "qmj_a1", func(ctx api.Context, c api.Cast) error {
		rep, err = ctx.Heal(api.HealSpec{Target: c.Caster, From: api.SettleRef{Effect: "t_heal"}})
		return err
	})
	r.pl.Combat.HP = 1_000_000 - 50
	r.castFully("qmj_a1")
	if err != nil || rep.Result.Effective != 50 || r.pl.Combat.HP != 1_000_000 {
		t.Fatalf("heal %+v (%v), HP %d", rep.Result, err, r.pl.Combat.HP)
	}
}

// BenchmarkHealResolve: one heal on the runtime path (P2-A03: at most
// 5 µs).
func BenchmarkHealResolve(b *testing.B) {
	r, _ := healRig(b, nil)
	tk := r.now()
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		r.peer.Combat.HP = 5000
		tk.At = num.Millis(i) * 10_000
		if _, err := r.sc.HealForTest(tk, r.pl, r.peer, "t_heal", false); err != nil {
			b.Fatal(err)
		}
	}
}

// ISS-272①: the scene row of a heal is chosen by the healed target, also
// when a player heals an ally: an ally out of player combat heals by the
// PVE row even while the healer fights players, an ally in player combat by
// the PVP row even when the healer does not (PVE heal 100%, PVP 50%,
// fixture).
func TestAllyHealSceneByTarget(t *testing.T) {
	for _, tc := range []struct {
		name           string
		healer, target bool // in player combat
		want           int64
	}{
		{"healer in PVP, ally not", true, false, 2000},
		{"ally in PVP, healer not", false, true, 1000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, _ := healRig(t, func(p *combat.Params) {
				sceneRow(p, combat.ScenePVE, func(s *combat.SceneModifier) { s.Heal, s.RecoveryCap = 10_000, 10_000 })
				sceneRow(p, combat.ScenePVP, func(s *combat.SceneModifier) { s.Heal, s.RecoveryCap = 5000, 10_000 })
			})
			pvp := entity.CombatState{Active: true, PVP: true, Since: r.at(), Last: r.at()}
			if tc.healer {
				r.pl.Combat.State = pvp
			}
			if tc.target {
				r.peer.Combat.State = pvp
			}
			r.peer.Combat.HP = 1000
			r.apply(t, r.pl, r.peer, "t_heal20")
			if got := r.peer.Combat.HP - 1000; got != tc.want {
				t.Fatalf("ally healed %d, want %d", got, tc.want)
			}
		})
	}
}
