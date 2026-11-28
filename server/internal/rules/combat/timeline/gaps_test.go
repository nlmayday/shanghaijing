package timeline

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// Kernel gaps closed before gate G05 (DEC-2026-089): multi-target hits,
// attribute buffs as aggregation sources, super armor, manual-node mana
// refunds, shields and interrupt refunds.

// fixedFighter attacks for exactly atk (no spread, no crit) and has no
// defense, so a hit deals atk × coefficient × the target's factors.
func fixedFighter(f kernelFile, id string, side int, atk, hp int64) Combatant {
	c := anchorFighter(f, id, side)
	c.Panel = panelOf(map[attr.StatID]int64{attr.StatAtkMin: atk, attr.StatAtkMax: atk, attr.StatHPMax: hp,
		attr.StatMPMax: 300, attr.StatMPRegen: 10000, attr.StatCritMult: 15000, attr.StatMoveSpeed: 5000})
	c.BasicAttack = skill.Contract{}
	c.Policy = Policy{Kind: PolicyFullRhythm}
	return c
}

func instant(id string, coef, cd int64) skill.Contract {
	return skill.Contract{SkillID: build.SkillID(id), Route: skill.RouteCore, Cooldown: num.Millis(cd), Coefficient: num.RatioFP(coef), ChargeCount: 1}
}

func dummies(f kernelFile, n int) []Combatant {
	var out []Combatant
	for i := range n {
		out = append(out, fixedFighter(f, fmt.Sprintf("z%d", i+1), 1, 1, 1<<40))
	}
	return out
}

func pve(limit num.Millis) Scenario {
	return Scenario{Kind: "dummy", Scene: combat.ScenePVE, TimeLimit: limit, Seed: 1, TargetCount: 1, RuleVersion: "r1", ConfigHash: "cfg"}
}

func hitsOf(r Result, skillID build.SkillID) []Event {
	var out []Event
	for _, e := range r.Events {
		if e.Kind == EventHit && e.Skill == skillID {
			out = append(out, e)
		}
	}
	return out
}

func unitOf(t *testing.T, r *runState, id string) *unit {
	t.Helper()
	for _, u := range r.units {
		if u.c.ID == id {
			return u
		}
	}
	t.Fatalf("no unit %s", id)
	return nil
}

// stepUntil runs the steps 0..until of a run built by newRun.
func stepUntil(t *testing.T, r *runState, until num.Millis) {
	t.Helper()
	for at := num.Millis(0); at <= until; at += r.p.Step {
		if at > 0 {
			r.regen()
		}
		if err := r.tick(at); err != nil {
			t.Fatal(err)
		}
		r.flush()
	}
}

func started(t *testing.T, p Params, sc Scenario, cs ...Combatant) *runState {
	t.Helper()
	r, err := newRun(p, sc, cs)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// 04 §5.2, 05 §4.4 "几何命中": a skill hits up to max_targets targets in its
// area, an area skill without max_targets every target, a single-target
// skill one; each target goes through the damage pipeline on its own.
func TestMultiTargetHits(t *testing.T) {
	p, f := loadKernel(t)
	for _, tc := range []struct {
		shape string
		max   int
		want  int
	}{{"SECTOR", 3, 3}, {"CIRCLE", 0, 5}, {"SINGLE", 1, 1}, {"SINGLE", 0, 1}} {
		a := fixedFighter(f, "a", 0, 1000, 1_000_000)
		s := instant("sweep", 10000, 10000)
		s.Shape, s.MaxTargets = tc.shape, tc.max
		a.SkillBar = []skill.Contract{s}
		r := run(t, p, pve(0+50), append([]Combatant{a}, dummies(f, 5)...)...)
		hs := hitsOf(r, "sweep")
		var targets []string
		for _, h := range hs {
			targets = append(targets, h.Target)
			if h.Damage.HPDamage != 1000 {
				t.Errorf("%s/%d: hit on %s for %d, want 1000", tc.shape, tc.max, h.Target, h.Damage.HPDamage)
			}
		}
		slices.Sort(targets)
		if len(slices.Compact(targets)) != tc.want || len(hs) != tc.want {
			t.Errorf("%s max %d: targets %v, want %d distinct", tc.shape, tc.max, targets, tc.want)
		}
	}
}

// 05 §6.3: a multi-target skill's lifesteal is full on the first target and
// lifesteal_secondary (30%) on each other target.
func TestMultiTargetLifesteal(t *testing.T) {
	p, f := loadKernel(t)
	a := fixedFighter(f, "a", 0, 1000, 1_000_000)
	a.Panel = panelOf(map[attr.StatID]int64{attr.StatAtkMin: 1000, attr.StatAtkMax: 1000, attr.StatHPMax: 1_000_000, attr.StatMPMax: 300,
		attr.StatMPRegen: 10000, attr.StatCritMult: 15000, attr.StatSkillLifesteal: 1000})
	s := instant("nova", 10000, 10000)
	s.Shape = "CIRCLE"
	a.SkillBar = []skill.Contract{s}
	r := run(t, p, pve(50), append([]Combatant{a}, dummies(f, 3)...)...)
	var raws []int64
	for _, e := range r.Events {
		if e.Kind == EventHeal && e.Note == "lifesteal" {
			raws = append(raws, e.Heal.Raw)
		}
	}
	if !slices.Equal(raws, []int64{100, 30, 30}) {
		t.Fatalf("lifesteal raws %v, want [100 30 30] (10%% of 1000, then 30%% of that)", raws)
	}
}

// 04 §5.2: the single-target factor applies when the cast hits one target,
// not by the scenario's declared target count.
func TestSingleTargetFactorByTargetsHit(t *testing.T) {
	p, f := loadKernel(t)
	a := fixedFighter(f, "a", 0, 1000, 1_000_000)
	s := instant("sweep", 10000, 10000)
	s.Shape, s.MaxTargets = "SECTOR", 5
	a.SkillBar = []skill.Contract{s}
	a.Mechanics.Skills = []SkillMod{{Skill: "sweep", SingleTarget: 7000}}
	sc := pve(50)
	sc.TargetCount = 5
	one := hitsOf(run(t, p, sc, a, dummies(f, 1)[0]), "sweep")
	three := hitsOf(run(t, p, pve(50), append([]Combatant{a}, dummies(f, 3)...)...), "sweep")
	if len(one) != 1 || one[0].Damage.HPDamage != 700 {
		t.Errorf("one target hit (scenario says 5): %+v, want one hit of 700", one)
	}
	if len(three) != 3 || three[0].Damage.HPDamage != 1000 {
		t.Errorf("three targets hit: %d hits, first %d, want 3 of 1000", len(three), three[0].Damage.HPDamage)
	}
}

func guardBuff() BuffDef {
	return BuffDef{ID: "zyw_a2_guard", Skill: "guard", Status: "buff_stat", Stat: attr.StatDamageReduction, Value: 2500, Duration: 3000, PVPSelfScale: true}
}

// 04 §6.2 金身诀: 25% damage reduction for 3 s, 12.5% in PVP (50%
// efficiency), as a combat source of the defender's aggregation (rule D3
// way 1): the hits taken inside the window resolve with the reduced
// damage, those after it at full.
func TestGuardReductionIsAttributeSource(t *testing.T) {
	p, f := loadKernel(t)
	for scene, want := range map[combat.SceneType][3]int64{combat.ScenePVE: {750, 1000, 2500}, combat.ScenePVP: {787, 900, 1250}} {
		d := fixedFighter(f, "d", 0, 1, 1_000_000)
		d.SkillBar = []skill.Contract{instant("guard", 0, 18000)}
		d.Mechanics.Buffs = []BuffDef{guardBuff()}
		e := fixedFighter(f, "e", 1, 1000, 1_000_000)
		e.BasicAttack = skill.Contract{SkillID: "jab", Route: skill.RouteBasic, Cooldown: 1000, Coefficient: num.RatioOne, ChargeCount: 1}
		sc := pve(4000)
		sc.Scene = scene
		got := map[num.Millis]int64{}
		for _, h := range hitsOf(run(t, p, sc, d, e), "jab") {
			got[h.At] = h.Damage.HPDamage
		}
		if got[1000] != want[0] || got[2000] != want[0] || got[4000] != want[1] {
			t.Errorf("%s: hits %v, want %d inside the 3 s window and %d after it", scene, got, want[0], want[1])
		}
		r := started(t, p, sc, d, e)
		stepUntil(t, r, 1000)
		if v := stat(&unitOf(t, r, "d").snap, attr.StatDamageReduction); v != want[2] {
			t.Errorf("%s: defender DAMAGE_REDUCTION %d inside the window, want %d", scene, v, want[2])
		}
	}
}

// 04 §6.2 不动壁: 25% block chance (12.5% in PVP) and 30% block reduction
// (not scaled) for 4 s, as combat sources; both end with the buff.
func TestWallBlockSources(t *testing.T) {
	p, f := loadKernel(t)
	for scene, chance := range map[combat.SceneType]int64{combat.ScenePVE: 2500, combat.ScenePVP: 1250} {
		d := fixedFighter(f, "d", 0, 1, 1_000_000)
		d.SkillBar = []skill.Contract{instant("wall", 0, 22000)}
		d.Mechanics.Buffs = []BuffDef{
			{ID: "zyw_j1_block", Skill: "wall", Status: "buff_stat", Stat: attr.StatBlockChance, Value: 2500, Duration: 4000, PVPSelfScale: true},
			{ID: "zyw_j1_block_reduction", Skill: "wall", Status: "buff_stat", Stat: attr.StatBlockReduction, Value: 3000, Duration: 4000},
		}
		sc := pve(5000)
		sc.Scene = scene
		r := started(t, p, sc, d, fixedFighter(f, "e", 1, 1, 1_000_000))
		stepUntil(t, r, 100)
		u := unitOf(t, r, "d")
		if c, red := stat(&u.snap, attr.StatBlockChance), stat(&u.snap, attr.StatBlockReduction); c != chance || red != 3000 {
			t.Errorf("%s: block chance %d reduction %d, want %d and 3000", scene, c, red, chance)
		}
		stepUntil(t, r, 4100)
		if c := stat(&u.snap, attr.StatBlockChance); c != 0 {
			t.Errorf("%s: block chance %d after the buff ended, want 0", scene, c)
		}
	}
}

// 04 §7.2 封脉术: 4 s of 35% anti-heal on the target as a combat source of
// the target; the 毒经 foundation node raises it to 45% on targets carrying
// 毒蚀 (HIGHEST keeps the larger). 04 §8.2 风缚场: 30% slow, likewise a
// source of the target: a negative MOVE_SPEED_BONUS (DEC-2026-092) that
// lowers the effective move speed.
func TestTargetDebuffSources(t *testing.T) {
	p, f := loadKernel(t)
	a := fixedFighter(f, "a", 0, 1000, 1_000_000)
	a.SkillBar = []skill.Contract{instant("seal", 10000, 14000)}
	a.Mechanics.Buffs = []BuffDef{
		{ID: "bcd_a3_anti_heal", Skill: "seal", Status: "anti_heal", OnTarget: true, Stat: attr.StatAntiHeal, Value: 3500, Duration: 4000},
		{ID: "bcd_du_zhuji", Skill: "seal", Status: "anti_heal", OnTarget: true, Stat: attr.StatAntiHeal, Value: 4500, Duration: 4000, RequireTarget: "poison_dot"},
		{ID: "wly_f1_slow", Skill: "seal", Status: "slow", OnTarget: true, Stat: attr.StatMoveSpeedBonus, Value: -3000, Duration: 4000},
	}
	z := dummies(f, 1)[0]
	r := started(t, p, pve(5000), a, z)
	stepUntil(t, r, 100)
	u := unitOf(t, r, "z1")
	if v := stat(&u.snap, attr.StatAntiHeal); v != 3500 {
		t.Errorf("anti-heal %d on a target without 毒蚀, want 3500", v)
	}
	if v := attr.EffectiveMoveSpeed(u.snap); v != 3500 {
		t.Errorf("move speed %d under the slow, want 5000 × 70%% = 3500", v)
	}
	stepUntil(t, r, 4100)
	if v, m := stat(&u.snap, attr.StatAntiHeal), attr.EffectiveMoveSpeed(u.snap); v != 0 || m != 5000 {
		t.Errorf("after 4 s anti-heal %d move speed %d, want 0 and 5000", v, m)
	}
	sc := pve(5000)
	sc.AssumeTarget = []string{"poison_dot"}
	r = started(t, p, sc, a, z)
	stepUntil(t, r, 100)
	if v := stat(&unitOf(t, r, "z1").snap, attr.StatAntiHeal); v != 4500 {
		t.Errorf("anti-heal %d on a target with 毒蚀, want 4500", v)
	}
}

// 05 §7.0, §7.0.1, §7.1: super armor blocks hard control and knockback but
// not root, and the interrupt judgement still runs.
func TestSuperArmor(t *testing.T) {
	p, f := loadKernel(t)
	for _, armored := range []bool{true, false} {
		d := fixedFighter(f, "d", 0, 1, 1_000_000)
		heavy := skill.Contract{SkillID: "heavy", Route: skill.RouteCore, Windup: 1500, CommitAt: 1500, Cooldown: 10000, Coefficient: 10000, Interruptible: true, ChargeCount: 1}
		d.SkillBar = []skill.Contract{instant("dash", 0, 14000), heavy}
		if armored {
			d.Mechanics.Buffs = []BuffDef{{ID: "qmj_a2_super_armor", Skill: "dash", Status: "super_armor", Duration: 800}}
		}
		e := fixedFighter(f, "e", 1, 1, 1_000_000)
		e.SkillBar = []skill.Contract{{SkillID: "slam", Route: skill.RouteCore, Windup: 300, CommitAt: 300, Cooldown: 20000, Coefficient: 10000,
			ApplyEffectIDs: []string{"STUN", "ROOT", "knockback"}, Duration: 1000, ChargeCount: 1}}
		r := run(t, p, pve(400), d, e)
		ctl := map[string]combat.ControlResult{}
		interrupted := false
		for _, ev := range r.Events {
			if ev.Kind == EventControl && ev.Target == "d" {
				ctl[ev.Control.StatusID] = ev.Control
			}
			if ev.Kind == EventInterrupt && ev.Source == "d" && ev.Skill == "heavy" {
				interrupted = true
			}
		}
		if ctl["STUN"].Applied == armored || ctl["knockback"].Applied == armored || !ctl["ROOT"].Applied {
			t.Errorf("armored %v: STUN %+v knockback %+v ROOT %+v", armored, ctl["STUN"], ctl["knockback"], ctl["ROOT"])
		}
		if armored && (ctl["STUN"].Reason != combat.ReasonSuperArmor || ctl["knockback"].Reason != combat.ReasonSuperArmor) {
			t.Errorf("blocked controls carry reasons %q and %q, want %q", ctl["STUN"].Reason, ctl["knockback"].Reason, combat.ReasonSuperArmor)
		}
		if !interrupted {
			t.Errorf("armored %v: the windup was not interrupted (super armor does not stop the judgement)", armored)
		}
	}
}

func manaEvents(r Result, id string) []Event {
	var out []Event
	for _, e := range r.Events {
		if e.Kind == EventMana && e.Source == id {
			out = append(out, e)
		}
	}
	return out
}

// 04 §5.3 青元金丹: consuming 3 剑气 restores 8% of max MP, once per 10 s;
// a consumption of fewer layers restores nothing.
func TestManaRefundOnConsume(t *testing.T) {
	p, f := loadKernel(t)
	m := manual(t, "qmj_qing")
	c := striker(f, m, 10000)
	c.Panel = panelOf(map[attr.StatID]int64{attr.StatAtkMin: 10000, attr.StatAtkMax: 10000, attr.StatHPMax: 1_000_000, attr.StatMPMax: 300, attr.StatCritMult: 15000})
	q := c.SkillBar[2]
	q.Cooldown, q.Cost = 3000, 100 // the refund never reaches the MP cap
	c.SkillBar = []skill.Contract{q}
	c.Mechanics.ManaRefunds = []ManaRefundRule{{Status: "sword_qi", MinStacks: 3, MaxMP: 800, ICD: 10000}}
	r := run(t, p, manualScenario(m, 12_000), c, woodDummy(f, m))
	full := map[num.Millis]bool{}
	for _, e := range resourceEvents(r, "sword_qi") {
		if e.Skill == "qmj_q1" && e.Note == "sword_qi:-3=0" {
			full[e.At] = true
		}
	}
	refunds := manaEvents(r, "a")
	if len(refunds) == 0 {
		t.Fatalf("no mana refund; full consumptions at %v", full)
	}
	for i, e := range refunds {
		if !full[e.At] || e.Note != "mp:+24" {
			t.Errorf("refund %+v, want +24 (8%% of 300) at a 3-layer consumption %v", e, full)
		}
		if i > 0 && e.At-refunds[i-1].At < 10000 {
			t.Errorf("refunds at %d and %d, closer than the 10 s ICD", refunds[i-1].At, e.At)
		}
	}
}

// 04 §5.3 青元元婴: 剑气回环 hitting 3 or more targets grants a 6% max HP
// shield for 3 s, once per 12 s; hitting two grants none.
func TestShieldOnMultiTargetHit(t *testing.T) {
	p, f := loadKernel(t)
	for n, want := range map[int]int{2: 0, 3: 1} {
		a := fixedFighter(f, "a", 0, 1000, 100_000)
		s := instant("loop", 14000, 10000)
		s.Shape, s.MaxTargets = "CIRCLE", 6
		a.SkillBar = []skill.Contract{s}
		a.Mechanics.Shields = []ShieldRule{{Skill: "loop", MinTargets: 3, MaxHP: 600, Duration: 3000, ICD: 12000}}
		evs := shieldEvents(run(t, p, pve(11_000), append([]Combatant{a}, dummies(f, n)...)...))
		if len(evs) != want || (want == 1 && evs[0].Shield.Effective != 6000) {
			t.Errorf("%d targets: shields %+v, want %d of 6000", n, evs, want)
		}
	}
}

// 04 §6.3 金刚炼气、筑基: a single hit of more than 8% max HP during 金身
// grants 坚守; when 金身 ends, 坚守 is consumed for a 6% max HP shield.
// Smaller hits grant nothing.
func TestSteadfastShieldAfterGuard(t *testing.T) {
	p, f := loadKernel(t)
	for atk, want := range map[int64]int{2000: 1, 500: 0} {
		d := fixedFighter(f, "d", 0, 1, 10_000)
		d.SkillBar = []skill.Contract{instant("guard", 0, 18000)}
		d.Mechanics.Buffs = []BuffDef{guardBuff()}
		d.Mechanics.Resources = []ResourceDef{{Status: "steadfast", Gains: []GainRule{{WhileBuff: "zyw_a2_guard", MinDamage: 800}}}}
		d.Mechanics.Shields = []ShieldRule{{AfterBuff: "zyw_a2_guard", Consume: "steadfast", MaxHP: 600}}
		e := fixedFighter(f, "e", 1, atk, 1_000_000)
		e.BasicAttack = skill.Contract{SkillID: "jab", Route: skill.RouteBasic, Cooldown: 5000, Coefficient: num.RatioOne, ChargeCount: 1}
		e.Policy.Kind = PolicyPriority
		sc := pve(4000)
		r := run(t, p, sc, d, e)
		gained := len(resourceEvents(r, "steadfast")) > 0
		evs := shieldEvents(r)
		if want == 1 && (!gained || len(evs) != 1 || evs[0].Shield.Effective != 600 || evs[0].At != 3000) {
			t.Errorf("attack %d: 坚守 %v shields %+v, want 坚守 and one 600 shield when 金身 ends at 3000", atk, gained, evs)
		}
		if want == 0 && (gained || len(evs) != 0) {
			t.Errorf("attack %d: 坚守 %v shields %+v, want none", atk, gained, evs)
		}
	}
}

// 04 §5.3 杀伐元婴: 断岳 interrupted costs no mana and enters 25% of its base
// cooldown instead of the default 50% / 50%.
func TestInterruptRefund(t *testing.T) {
	p, f := loadKernel(t)
	for _, refund := range []bool{true, false} {
		d := fixedFighter(f, "d", 0, 1, 1_000_000)
		d.Panel = panelOf(map[attr.StatID]int64{attr.StatAtkMin: 1, attr.StatAtkMax: 1, attr.StatHPMax: 1_000_000, attr.StatMPMax: 300, attr.StatCritMult: 15000})
		d.SkillBar = []skill.Contract{{SkillID: "qmj_s1", Route: skill.RouteCore, Windup: 650, CommitAt: 650, Cooldown: 16000, Cost: 10, Coefficient: 23000, Interruptible: true, ChargeCount: 1}}
		if refund {
			d.Mechanics.Interrupts = []InterruptRule{{Skill: "qmj_s1", MPCost: 0, Cooldown: 2500}}
		}
		e := fixedFighter(f, "e", 1, 1, 1_000_000)
		e.SkillBar = []skill.Contract{{SkillID: "slam", Route: skill.RouteCore, Windup: 300, CommitAt: 300, Cooldown: 60000, Coefficient: 10000,
			ApplyEffectIDs: []string{"STUN"}, Duration: 100, ChargeCount: 1}}
		r := run(t, p, pve(9000), d, e)
		spent, next := breakdown(r, "d").ResourceSpent, num.Millis(-1)
		for _, ev := range r.Events {
			if ev.Kind == EventCast && ev.Source == "d" && ev.At > 0 && next < 0 {
				next = ev.At
			}
		}
		// The recast commits before the limit and spends its full cost 10.
		want := [2]int64{5 + 10, 8300}
		if refund {
			want = [2]int64{0 + 10, 4300}
		}
		if spent != want[0] || int64(next) != want[1] {
			t.Errorf("refund %v: spent %d, recast at %d, want %d and %d", refund, spent, next, want[0], want[1])
		}
	}
}

// 04 §6.2 震脉反击: without a counter it still casts, at 80%.
func TestZhenMaiWithoutCounter(t *testing.T) {
	p, f := loadKernel(t)
	m := manual(t, "zyw_xue")
	m.DummyIntervalMS = 0
	c := striker(f, m, 10000)
	c.SkillBar = c.SkillBar[2:] // 震脉反击 only
	c.BasicAttack = skill.Contract{}
	h, ok := firstHit(run(t, p, manualScenario(m, 1000), c, woodDummy(f, m)), "zyw_x2")
	if !ok || h.Damage.HPDamage != 12800 {
		t.Fatalf("震脉反击 without counter: hit %v for %d, want 160%% × 80%% = 12800", ok, h.Damage.HPDamage)
	}
}

// 04 §8.3 契兽筑基: 灵兽扑袭 refreshes 兽印 only on a target already marked;
// on an unmarked target it applies none.
func TestPounceRefreshesOnlyMarked(t *testing.T) {
	p, f := loadKernel(t)
	m := manual(t, "wly_qi")
	m.AssumeTarget = nil
	c := striker(f, m, 10000)
	c.SkillBar = c.SkillBar[:1] // 灵兽扑袭 only
	c.BasicAttack = skill.Contract{}
	r := run(t, p, manualScenario(m, 7000), c, woodDummy(f, m))
	if n := len(hitsOf(r, "wly_a1")); n != 2 {
		t.Fatalf("灵兽扑袭 hit %d times, want 2", n)
	}
	for _, e := range resourceEvents(r, "mark") {
		if strings.Contains(e.Note, ":+") {
			t.Fatalf("灵兽扑袭 on an unmarked target applied 兽印: %+v", e)
		}
	}
}

// 04 §8.3 御风筑基: a 缚灵术 hit cuts 御风步's remaining cooldown by 1 s,
// once per 10 s.
func TestBindingCutsStepCooldown(t *testing.T) {
	p, f := loadKernel(t)
	m := manual(t, "wly_feng")
	c := striker(f, m, 10000)
	step, bind := c.SkillBar[1], c.SkillBar[0]
	c.SkillBar = []skill.Contract{step, bind}
	c.BasicAttack = skill.Contract{}
	r := run(t, p, manualScenario(m, 16_000), c, woodDummy(f, m))
	var at []num.Millis
	for _, e := range r.Events {
		if e.Kind == EventCast && e.Skill == "wly_a3" {
			at = append(at, e.At)
		}
	}
	if len(at) < 2 || at[1] != 13200 {
		t.Fatalf("御风步 cast at %v, want the second at 13200 (15200 − 2 × 1 s)", at)
	}
}
