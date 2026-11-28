package combat

import (
	"math"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
)

func healer(atk, healBonus, shieldBonus int64) attr.Snapshot {
	return snap(5, avgAttack(atk, map[attr.StatID]int64{attr.StatHealBonus: healBonus, attr.StatShieldBonus: shieldBonus}))
}

func patient(maxHP, received, anti int64) attr.Snapshot {
	return snap(6, map[attr.StatID]int64{attr.StatHPMax: maxHP, attr.StatHealReceived: received, attr.StatAntiHeal: anti})
}

// §6.1, TC-HEAL-001: (100×2+100) ×1.2×1.1×0.6×0.7 = 166.32; target missing
// 100 HP heals 100.
func TestS61HealFormulaTCHEAL001(t *testing.T) {
	p := testParams(t)
	in := HealInput{
		Caster: healer(100, 2000, 0), Target: patient(100000, 1000, 4000),
		Scene: ScenePVP, Base: 100, Coefficient: 20000, Missing: 100,
	}
	r, w, err := ResolveHeal(p, in, RecoveryWindow{})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(r.Steps[0].Value-166.32) > 1e-9 || r.Raw != 166 {
		t.Fatalf("theoretical %v raw %d, want 166.32 and 166", r.Steps[0].Value, r.Raw)
	}
	if r.Effective != 100 || r.Overheal != 66 || r.BudgetClipped != 0 {
		t.Fatalf("effective %d overheal %d clipped %d", r.Effective, r.Overheal, r.BudgetClipped)
	}
	if len(w.Entries) != 1 || w.Entries[0].Amount != 100 {
		t.Fatalf("window %+v", w)
	}
	if r.FormulaVersion != p.FormulaVersion || r.CasterPanelVersion != 5 || r.TargetPanelVersion != 6 {
		t.Fatalf("audit fields %+v", r)
	}
	in.Missing = 1000
	r, _, _ = ResolveHeal(p, in, RecoveryWindow{})
	if r.Effective != 166 {
		t.Fatalf("full heal %d, want 166 (no crit, floor)", r.Effective)
	}
}

// §6.4, TC-REC-001: a PVP target recovering 20% then 15% of max HP within 5 s
// gets 20% then only 10%; once the first entry slides out the budget returns.
func TestS64RecoveryBudgetTCREC001(t *testing.T) {
	p := testParams(t)
	w := RecoveryWindow{}
	spend := func(amount int64, at int64) (int64, int64) {
		t.Helper()
		g, c, nw, err := SpendRecovery(p, RecoveryInput{Scene: ScenePVP, MaxHP: 10000, Amount: amount, At: msOf(at)}, w)
		if err != nil {
			t.Fatal(err)
		}
		w = nw
		return g, c
	}
	if g, _ := spend(2000, 0); g != 2000 {
		t.Fatalf("first %d", g)
	}
	if g, c := spend(1500, 1000); g != 1000 || c != 500 {
		t.Fatalf("second %d clipped %d, want 1000 and 500", g, c)
	}
	if g, _ := spend(1, 4999); g != 0 {
		t.Fatalf("budget not exhausted: %d", g)
	}
	if g, _ := spend(2500, 5000); g != 2000 { // entry at 0 slid out; 1000 still counts
		t.Fatalf("after slide-out %d, want 2000", g)
	}
	for _, e := range w.Entries {
		if e.At <= 0 {
			t.Fatalf("expired entry kept: %+v", w.Entries)
		}
	}
}

// §6.4 table: each scene's five-second cap, heal coefficient and lifesteal
// efficiency; CAVE uses the PVP row while the target is in player combat.
func TestS64SceneTable(t *testing.T) {
	p := testParams(t)
	cases := []struct {
		scene     SceneType
		pvpTarget bool
		cap       int64
		heal      int64 // heal of base 1000
		lifesteal int64 // 10% of 1000 HP loss
	}{
		{ScenePVE, false, 4000, 1000, 100},
		{SceneCave, false, 3500, 1000, 100},
		{SceneCave, true, 3000, 1000, 100},
		{ScenePVP, false, 3000, 700, 50},
		{SceneDuel, false, 3000, 700, 50},
		{SceneVeinWar, false, 2500, 650, 50},
	}
	for _, c := range cases {
		g, _, _, err := SpendRecovery(p, RecoveryInput{Scene: c.scene, TargetInPVPCombat: c.pvpTarget, MaxHP: 10000, Amount: 9999}, RecoveryWindow{})
		if err != nil || g != c.cap {
			t.Errorf("%s pvp=%v: cap %d (%v), want %d", c.scene, c.pvpTarget, g, err, c.cap)
		}
		h, _, _ := ResolveHeal(p, HealInput{Caster: healer(0, 0, 0), Target: patient(100000, 0, 0), Scene: c.scene, Base: 1000, Missing: 5000}, RecoveryWindow{})
		if h.Effective != c.heal {
			t.Errorf("%s: heal %d, want %d", c.scene, h.Effective, c.heal)
		}
		ls, _, _ := ResolveLifesteal(p, LifestealInput{Attacker: lifestealer(1000, 0), Scene: c.scene, HPLoss: 1000, Basic: true, Missing: 5000}, RecoveryWindow{})
		if ls.Effective != c.lifesteal {
			t.Errorf("%s: lifesteal %d, want %d", c.scene, ls.Effective, c.lifesteal)
		}
	}
}

func lifestealer(basic, skill int64) attr.Snapshot {
	return snap(7, map[attr.StatID]int64{attr.StatHPMax: 100000, attr.StatBasicLifesteal: basic, attr.StatSkillLifesteal: skill})
}

// §6.4: area heals from several casters within 1 s fall off by source order
// (1–4 full, 5–8 70%, 9+ 50%) before the budget; single-target heals do not.
func TestS64AreaFalloffThenBudget(t *testing.T) {
	p := testParams(t)
	want := map[int]int64{1: 1000, 4: 1000, 5: 700, 8: 700, 9: 500, 20: 500}
	for seq, w := range want {
		r, _, err := ResolveHeal(p, HealInput{Caster: healer(0, 0, 0), Target: patient(100000, 0, 0), Scene: ScenePVE, Base: 1000, Missing: 5000, Area: true, SourceSeq: seq}, RecoveryWindow{})
		if err != nil || r.Effective != w {
			t.Errorf("area seq %d: %d (%v), want %d", seq, r.Effective, err, w)
		}
		single, _, _ := ResolveHeal(p, HealInput{Caster: healer(0, 0, 0), Target: patient(100000, 0, 0), Scene: ScenePVE, Base: 1000, Missing: 5000, SourceSeq: seq}, RecoveryWindow{})
		if single.Effective != 1000 {
			t.Errorf("single seq %d: %d, want 1000", seq, single.Effective)
		}
	}
	// Falloff first, then the budget: 700 after falloff against 600 remaining.
	w := RecoveryWindow{Entries: []RecoveryEntry{{At: 0, Amount: 3400}}}
	r, _, _ := ResolveHeal(p, HealInput{Caster: healer(0, 0, 0), Target: patient(10000, 0, 0), Scene: ScenePVE, Base: 1000, Missing: 5000, Area: true, SourceSeq: 5, At: 100}, w)
	if r.Effective != 600 || r.BudgetClipped != 100 {
		t.Fatalf("falloff then budget: effective %d clipped %d, want 600 and 100", r.Effective, r.BudgetClipped)
	}
	if _, _, err := ResolveHeal(p, HealInput{Caster: healer(0, 0, 0), Target: patient(100, 0, 0), Scene: ScenePVE, Area: true}, RecoveryWindow{}); err == nil {
		t.Fatal("area heal without source order accepted")
	}
}

// §6.5, TC-SELF-001: field PVP, a caster in player combat shields itself for
// 12% → 6%, an ally for 8% → 8%; skills that already halve are not halved again.
func TestS65SelfScaleTCSELF001(t *testing.T) {
	p := testParams(t)
	shield := func(self, inPVP, exempt bool, scene SceneType, ratio int64) int64 {
		t.Helper()
		r, _, err := ResolveShield(p, ShieldInput{
			Caster: healer(100, 0, 0), Target: patient(10000, 0, 0), Scene: scene, MaxHPRatio: bps(ratio),
			Kind: "k", ID: "s", ExpiresAt: 9000, SelfCast: self, CasterInPVPCombat: inPVP, SelfScaleExempt: exempt,
		}, TargetState{HP: 10000})
		if err != nil {
			t.Fatal(err)
		}
		return r.Effective
	}
	if got := shield(true, true, false, ScenePVP, 1200); got != 600 {
		t.Errorf("self 12%% in PVP: %d, want 600", got)
	}
	if got := shield(false, true, false, ScenePVP, 800); got != 800 {
		t.Errorf("ally 8%%: %d, want 800", got)
	}
	if got := shield(true, true, true, ScenePVP, 600); got != 600 {
		t.Errorf("skill row already halved: %d, want 600", got)
	}
	if got := shield(true, false, false, ScenePVE, 1200); got != 1200 {
		t.Errorf("fighting monsters only: %d, want 1200", got)
	}
	if got := shield(true, true, false, SceneCave, 1200); got != 600 {
		t.Errorf("cave player fight: %d, want 600", got)
	}
	if got := shield(true, false, false, SceneVeinWar, 1200); got != 600 {
		t.Errorf("formal battlefield: %d, want 600 regardless of state", got)
	}
	heal, _, _ := ResolveHeal(p, HealInput{Caster: healer(0, 0, 0), Target: patient(100000, 0, 0), Scene: ScenePVP, Base: 1000, Missing: 5000, SelfCast: true, CasterInPVPCombat: true}, RecoveryWindow{})
	if heal.Effective != 350 { // 1000 × 0.7 × 0.5
		t.Errorf("self heal in PVP: %d, want 350", heal.Effective)
	}
}

// §6.5: the PVP self scaling sits after the scene heal coefficient and before
// the five-second budget.
func TestS65ScaleAfterSceneBeforeBudget(t *testing.T) {
	p := testParams(t)
	w := RecoveryWindow{Entries: []RecoveryEntry{{At: 0, Amount: 2700}}} // 300 of 3000 left
	r, _, err := ResolveHeal(p, HealInput{Caster: healer(0, 0, 0), Target: patient(10000, 0, 0), Scene: ScenePVP, Base: 1000, Missing: 5000, SelfCast: true, CasterInPVPCombat: true, At: 10}, w)
	if err != nil {
		t.Fatal(err)
	}
	// 1000 × 0.7 = 700 → × 0.5 = 350 → budget 300. Budget first would give 150.
	if r.Effective != 300 || r.BudgetClipped != 50 {
		t.Fatalf("effective %d clipped %d, want 300 and 50", r.Effective, r.BudgetClipped)
	}
	order := []Step{StepHealTheoretical, StepHealSelfScale, StepHealFalloff, StepHealBudget}
	for i, s := range order {
		if r.Steps[i].Step != s {
			t.Fatalf("step %d = %s, want %s", i, r.Steps[i].Step, s)
		}
	}
}

// §6.2, TC-SHIELD-001: with a 35% shield of another kind, a new 12% shield
// only adds 5%; the total stays at 40%.
func TestS62ShieldTotalCapTCSHIELD001(t *testing.T) {
	p := testParams(t)
	tgt := TargetState{HP: 10000, Shields: []Shield{{ID: "a", Kind: "A", Remaining: 3500, ExpiresAt: 9000}}}
	r, after, err := ResolveShield(p, ShieldInput{Caster: healer(0, 0, 0), Target: patient(10000, 0, 0), Scene: ScenePVE, MaxHPRatio: 1200, Kind: "B", ID: "b", ExpiresAt: 8000}, tgt)
	if err != nil {
		t.Fatal(err)
	}
	if r.Effective != 500 || r.Clipped != 700 {
		t.Fatalf("effective %d clipped %d, want 500 and 700", r.Effective, r.Clipped)
	}
	if total := after.Shields[0].Remaining + after.Shields[1].Remaining; total != 4000 {
		t.Fatalf("total %d, want 4000", total)
	}
	if tgt.Shields[0].Remaining != 3500 || len(tgt.Shields) != 1 {
		t.Fatal("input state mutated")
	}
}

// §6.2 and §10.3: same-kind shields keep the higher remaining value; one
// shield is capped at 25% of max HP; the formula includes attack, flat, max
// HP share and shield bonus.
func TestS62ShieldSameKindAndSingleCap(t *testing.T) {
	p := testParams(t)
	tgt := TargetState{HP: 10000, Shields: []Shield{{ID: "old", Kind: "A", Remaining: 900, ExpiresAt: 3000}}}
	in := ShieldInput{Caster: healer(100, 0, 1000), Target: patient(10000, 0, 0), Scene: ScenePVE, Coefficient: 20000, Flat: 100, MaxHPRatio: 500, Kind: "A", ID: "new", ExpiresAt: 9000}
	r, after, err := ResolveShield(p, in, tgt) // (200 + 100 + 500) × 1.1 = 880 < 900
	if err != nil {
		t.Fatal(err)
	}
	if r.Raw != 880 || r.Effective != 0 || len(after.Shields) != 1 || after.Shields[0].Remaining != 900 {
		t.Fatalf("weaker same-kind shield: %+v %+v", r, after.Shields)
	}
	in.MaxHPRatio = 1000 // (200+100+1000)×1.1 = 1430
	r, after, _ = ResolveShield(p, in, tgt)
	if r.Effective != 530 || len(after.Shields) != 1 || after.Shields[0].Remaining != 1430 || after.Shields[0].ExpiresAt != 9000 {
		t.Fatalf("stronger same-kind shield: %+v %+v", r, after.Shields)
	}
	in.MaxHPRatio = 4000
	r, _, _ = ResolveShield(p, in, TargetState{HP: 10000})
	if r.Effective != 2500 {
		t.Fatalf("single shield cap: %d, want 2500", r.Effective)
	}
}

// §6.2 and §6.4: different-kind shields absorb in order of earliest expiry;
// shields never spend the recovery budget.
func TestS62ShieldEarliestExpiryFirst(t *testing.T) {
	p := testParams(t)
	tgt := TargetState{HP: 1000, Shields: []Shield{
		{ID: "late", Kind: "A", Remaining: 300, ExpiresAt: 5000},
		{ID: "early", Kind: "B", Remaining: 200, ExpiresAt: 3000},
	}}
	d, err := ApplyDamage(p, HitResult{Final: 400, Raw: 500, Mitigated: 100}, tgt)
	if err != nil {
		t.Fatal(err)
	}
	if d.Shielded != 400 || d.HPDamage != 0 || len(d.Target.Shields) != 1 || d.Target.Shields[0].ID != "late" || d.Target.Shields[0].Remaining != 100 {
		t.Fatalf("absorption order wrong: %+v", d)
	}
	if len(tgt.Shields) != 2 || tgt.Shields[0].Remaining != 300 {
		t.Fatal("input state mutated")
	}
}

// §6.3, TC-LS-001: shields absorb 700 and HP drops 100; lifesteal 10% and PVP
// efficiency 0.5 give 5.
func TestS63LifestealTCLS001(t *testing.T) {
	p := testParams(t)
	d, err := ApplyDamage(p, HitResult{Final: 800, Raw: 800}, TargetState{HP: 5000, Shields: []Shield{{ID: "s", Kind: "A", Remaining: 700, ExpiresAt: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	if d.Shielded != 700 || d.HPDamage != 100 || d.Target.HP != 4900 || d.Lethal {
		t.Fatalf("damage %+v", d)
	}
	r, _, err := ResolveLifesteal(p, LifestealInput{Attacker: lifestealer(1000, 0), Scene: ScenePVP, HPLoss: d.HPDamage, Basic: true, Missing: 5000}, RecoveryWindow{})
	if err != nil || r.Effective != 5 {
		t.Fatalf("lifesteal %d (%v), want 5", r.Effective, err)
	}
}

// §6.3: only actual HP loss counts; overflow beyond the target's HP, DOT,
// reflect, environment and derived damage do not lifesteal; skill lifesteal
// needs an authorised skill; secondary targets give 30%.
func TestS63LifestealRules(t *testing.T) {
	p := testParams(t)
	d, _ := ApplyDamage(p, HitResult{Final: 900}, TargetState{HP: 300})
	if d.HPDamage != 300 || !d.Lethal || d.Target.HP != 0 {
		t.Fatalf("overflow: %+v", d)
	}
	base := LifestealInput{Attacker: lifestealer(1000, 2000), Scene: ScenePVE, HPLoss: 1000, Basic: true, Missing: 100000}
	cases := []struct {
		name string
		mut  func(*LifestealInput)
		want int64
	}{
		{"basic", func(*LifestealInput) {}, 100},
		{"excluded (DOT, reflect, environment, derived)", func(in *LifestealInput) { in.Excluded = true }, 0},
		{"unauthorised skill", func(in *LifestealInput) { in.Basic = false }, 0},
		{"authorised skill", func(in *LifestealInput) { in.Basic = false; in.Authorised = true }, 200},
		{"second target", func(in *LifestealInput) { in.TargetOrdinal = 1 }, 30},
		{"missing caps it", func(in *LifestealInput) { in.Missing = 40 }, 40},
	}
	for _, c := range cases {
		in := base
		c.mut(&in)
		r, _, err := ResolveLifesteal(p, in, RecoveryWindow{})
		if err != nil || r.Effective != c.want {
			t.Errorf("%s: %d (%v), want %d", c.name, r.Effective, err, c.want)
		}
	}
}

func TestHealParamsValidate(t *testing.T) {
	good := testParams(t)
	muts := map[string]func(*Params){
		"window":       func(p *Params) { p.Heal.RecoveryWindow = 0 },
		"self effect":  func(p *Params) { p.Heal.PVPSelfEffect = -1 },
		"single cap":   func(p *Params) { p.Heal.ShieldSingleCap = 20000 },
		"falloff":      func(p *Params) { p.Heal.AreaFalloff = nil },
		"falloff from": func(p *Params) { p.Heal.AreaFalloff = []FalloffStep{{FromSeq: 2, Factor: 1}} },
		"secondary":    func(p *Params) { p.Heal.LifestealSecondary = -1 },
	}
	for name, m := range muts {
		p := good
		p.Heal.AreaFalloff = append([]FalloffStep(nil), good.Heal.AreaFalloff...)
		m(&p)
		if p.Validate() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
