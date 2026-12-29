package timeline

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

type kernelFile struct {
	TickHz int `json:"tick_hz"`
	Combat struct {
		FormulaVersion string `json:"formula_version"`
		ConfigHash     string `json:"config_hash"`
		CritCapBPS     int64  `json:"crit_cap_bps"`
		Scenes         []struct {
			Scene          string `json:"scene"`
			DamageFP       int64  `json:"damage_fp"`
			HealFP         int64  `json:"heal_fp"`
			LifestealFP    int64  `json:"lifesteal_fp"`
			SelfEffectFP   int64  `json:"self_effect_fp"`
			RecoveryCapBPS int64  `json:"recovery_cap_bps"`
		} `json:"scenes"`
		Heal struct {
			RecoveryWindowMS      int64 `json:"recovery_window_ms"`
			PVPSelfEffectFP       int64 `json:"pvp_self_effect_fp"`
			ShieldSingleCapBPS    int64 `json:"shield_single_cap_bps"`
			ShieldTotalCapBPS     int64 `json:"shield_total_cap_bps"`
			LifestealSecondaryBPS int64 `json:"lifesteal_secondary_bps"`
			AreaFalloffWindowMS   int64 `json:"area_falloff_window_ms"`
			AreaFalloff           []struct {
				FromSeq   int   `json:"from_seq"`
				FactorBPS int64 `json:"factor_bps"`
			} `json:"area_falloff"`
		} `json:"heal"`
		Control struct {
			DRStepsBPS               []int64 `json:"dr_steps_bps"`
			DRResetMS                int64   `json:"dr_reset_ms"`
			MinControlMS             int64   `json:"min_control_ms"`
			InterruptibleWindupMinMS int64   `json:"interruptible_windup_min_ms"`
			PlayerCastStability      int     `json:"player_cast_stability"`
			BossCastStability        int     `json:"boss_cast_stability"`
			OnInterruptMPCostBPS     int64   `json:"on_interrupt_mp_cost_bps"`
			OnInterruptCooldownBPS   int64   `json:"on_interrupt_cooldown_bps"`
		} `json:"control"`
		Statuses []struct {
			ID               string   `json:"id"`
			Category         string   `json:"category"`
			Stack            string   `json:"stack"`
			Dispel           string   `json:"dispel"`
			End              []string `json:"end"`
			DRGroup          string   `json:"dr_group"`
			InterruptPower   int      `json:"interrupt_power"`
			SuperArmorImmune bool     `json:"super_armor_immune"`
			MaxStacks        int      `json:"max_stacks"`
			KnockbackMM      int64    `json:"knockback_distance_mm"`
			KnockbackMS      int64    `json:"knockback_window_ms"`
		} `json:"statuses"`
		Triggers struct {
			MaxDepth      int   `json:"max_depth"`
			DefaultICDMS  int64 `json:"default_icd_ms"`
			MinICDMS      int64 `json:"min_icd_ms"`
			RatePerWindow int   `json:"rate_per_window"`
			RateWindowMS  int64 `json:"rate_window_ms"`
		} `json:"triggers"`
	} `json:"combat"`
	Skill struct {
		FormulaVersion          string `json:"formula_version"`
		CooldownReductionCapBPS int64  `json:"cooldown_reduction_cap_bps"`
		MinCooldownMS           int64  `json:"min_cooldown_ms"`
		AttackSpeedCapBPS       int64  `json:"attack_speed_cap_bps"`
		BasicIntervalFloorMS    int64  `json:"basic_interval_floor_ms"`
		MaxDisplacementMM       int64  `json:"max_displacement_mm"`
		FinisherDisplacementMM  int64  `json:"finisher_displacement_mm"`
		MaxResource             int64  `json:"max_resource"`
	} `json:"skill"`
	Anchor struct {
		AtkMin          int64 `json:"atk_min"`
		AtkMax          int64 `json:"atk_max"`
		HP              int64 `json:"hp"`
		Def             int64 `json:"def"`
		K               int64 `json:"k"`
		CritBPS         int64 `json:"crit_bps"`
		CritMultBPS     int64 `json:"crit_mult_bps"`
		MP              int64 `json:"mp"`
		MPRegenBPS      int64 `json:"mp_regen_bps"`
		BasicIntervalMS int64 `json:"basic_interval_ms"`
	} `json:"anchor"`
	TTK struct {
		ExpectedS    float64 `json:"expected_s"`
		ToleranceBPS int64   `json:"tolerance_bps"`
		Seeds        int     `json:"seeds"`
	} `json:"ttk"`
}

func loadKernel(t testing.TB) (Params, kernelFile) {
	t.Helper()
	b, err := os.ReadFile("testdata/kernel.json")
	if err != nil {
		t.Fatal(err)
	}
	var f kernelFile
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	c := f.Combat
	cp := combat.Params{FormulaVersion: c.FormulaVersion, ConfigHash: c.ConfigHash, StepOrder: combat.StepOrder(), CritCap: num.BPS(c.CritCapBPS)}
	for _, s := range c.Scenes {
		cp.Scenes = append(cp.Scenes, combat.SceneModifier{Scene: combat.SceneType(s.Scene), Damage: num.RatioFP(s.DamageFP), Heal: num.RatioFP(s.HealFP),
			Lifesteal: num.RatioFP(s.LifestealFP), SelfEffect: num.RatioFP(s.SelfEffectFP), RecoveryCap: num.BPS(s.RecoveryCapBPS)})
	}
	h := c.Heal
	cp.Heal = combat.HealParams{RecoveryWindow: num.Millis(h.RecoveryWindowMS), PVPSelfEffect: num.RatioFP(h.PVPSelfEffectFP),
		ShieldSingleCap: num.BPS(h.ShieldSingleCapBPS), ShieldTotalCap: num.BPS(h.ShieldTotalCapBPS),
		LifestealSecondary: num.BPS(h.LifestealSecondaryBPS), AreaFalloffWindow: num.Millis(h.AreaFalloffWindowMS)}
	for _, a := range h.AreaFalloff {
		cp.Heal.AreaFalloff = append(cp.Heal.AreaFalloff, combat.FalloffStep{FromSeq: a.FromSeq, Factor: num.BPS(a.FactorBPS)})
	}
	k := c.Control
	cp.Control = combat.ControlParams{DRReset: num.Millis(k.DRResetMS), MinControl: num.Millis(k.MinControlMS),
		InterruptibleWindupMin: num.Millis(k.InterruptibleWindupMinMS), PlayerCastStability: k.PlayerCastStability,
		BossCastStability: k.BossCastStability, OnInterruptMPCost: num.BPS(k.OnInterruptMPCostBPS), OnInterruptCooldown: num.BPS(k.OnInterruptCooldownBPS)}
	for _, v := range k.DRStepsBPS {
		cp.Control.DRSteps = append(cp.Control.DRSteps, num.BPS(v))
	}
	for _, s := range c.Statuses {
		d := combat.StatusDef{ID: s.ID, Category: combat.StatusCategory(s.Category), Stack: combat.StackRule(s.Stack), Dispel: combat.DispelLevel(s.Dispel),
			DRGroup: s.DRGroup, InterruptPower: s.InterruptPower, SuperArmorImmune: s.SuperArmorImmune, MaxStacks: s.MaxStacks,
			KnockbackDistance: num.Millimetres(s.KnockbackMM), KnockbackWindow: num.Millis(s.KnockbackMS)}
		for _, e := range s.End {
			d.EndRules = append(d.EndRules, combat.EndRule(e))
		}
		cp.Control.Statuses = append(cp.Control.Statuses, d)
	}
	// The formal rows the manuals use that kernel.json does not carry
	// (testdata/formal_manuals.json, generated from data/config).
	for _, s := range formalStatuses(t) {
		if !slices.ContainsFunc(cp.Control.Statuses, func(d combat.StatusDef) bool { return d.ID == s.ID }) {
			cp.Control.Statuses = append(cp.Control.Statuses, s)
		}
	}
	tr := c.Triggers
	cp.Triggers = combat.TriggerParams{MaxDepth: tr.MaxDepth, DefaultICD: num.Millis(tr.DefaultICDMS), MinICD: num.Millis(tr.MinICDMS), RatePerWindow: tr.RatePerWindow, RateWindow: num.Millis(tr.RateWindowMS)}
	s := f.Skill
	sp := skill.Params{FormulaVersion: s.FormulaVersion, CooldownReductionCap: num.BPS(s.CooldownReductionCapBPS), MinCooldown: num.Millis(s.MinCooldownMS),
		AttackSpeedCap: num.BPS(s.AttackSpeedCapBPS), BasicIntervalFloor: num.Millis(s.BasicIntervalFloorMS),
		MaxDisplacement: num.Millimetres(s.MaxDisplacementMM), FinisherDisplacement: num.Millimetres(s.FinisherDisplacementMM),
		MaxResource: s.MaxResource, SlotUnlockNodes: []build.Node{1}, CurrentManualMax: 1, Mana: skill.ManaParams{BaseRegen: 150, PeakWindow: 3000}}
	p := Params{FormulaVersion: "timeline-test-v1", Step: StepFromTickHz(f.TickHz), Combat: cp, Skill: sp}
	if err := p.Validate(); err != nil {
		t.Fatalf("params invalid: %v", err)
	}
	return p, f
}

// panelOf builds a combat-layer panel from stat values.
func panelOf(vals map[attr.StatID]int64) attr.Panel {
	stats := map[attr.StatID]attr.StatValue{}
	for _, s := range attr.AllStats() {
		stats[s] = attr.StatValue{Stat: s, Effective: vals[s]}
	}
	return attr.Panel{Version: 1, Layer: attr.LayerCombat, Stats: stats}
}

// anchorFighter is the 02_requirements/04 §3 standard anchor with only its
// basic attack.
func anchorFighter(f kernelFile, id string, side int) Combatant {
	a := f.Anchor
	return Combatant{
		ID: id, Side: side,
		Panel: panelOf(map[attr.StatID]int64{
			attr.StatAtkMin: a.AtkMin, attr.StatAtkMax: a.AtkMax, attr.StatHPMax: a.HP, attr.StatDef: a.Def,
			attr.StatCritChance: a.CritBPS, attr.StatCritMult: a.CritMultBPS, attr.StatMPMax: a.MP, attr.StatMPRegen: a.MPRegenBPS,
		}),
		Anchors:     attr.NodeAnchors{Node: 5, K: a.K, Attack: 100, HP: a.HP, Defense: a.Def},
		BasicAttack: skill.Contract{SkillID: build.SkillID("basic-" + id), Route: skill.RouteBasic, Cooldown: num.Millis(a.BasicIntervalMS), Coefficient: num.RatioOne, ChargeCount: 1},
		Policy:      Policy{Kind: PolicyPriority},
	}
}

func pvp(seed uint64, limit num.Millis) Scenario {
	return Scenario{Kind: "duel", Scene: combat.ScenePVP, TimeLimit: limit, Seed: seed, RuleVersion: "r1", ConfigHash: "cfg-timeline"}
}

func run(t testing.TB, p Params, sc Scenario, cs ...Combatant) Result {
	t.Helper()
	r, err := Run(p, sc, cs)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return r
}

// The step is the millisecond length of world_runtime.tick_hz.
func TestStepFromTickHz(t *testing.T) {
	if StepFromTickHz(20) != 50 || StepFromTickHz(30) != 33 {
		t.Fatalf("steps %d %d", StepFromTickHz(20), StepFromTickHz(30))
	}
	p, _ := loadKernel(t)
	bad := p
	bad.Step = 0
	if bad.Validate() == nil {
		t.Fatal("zero step accepted")
	}
}

// Same input and seed give the same event log; another seed differs; every
// event lies on the step grid.
func TestDeterministicReplay(t *testing.T) {
	p, f := loadKernel(t)
	a := run(t, p, pvp(7, 120_000), anchorFighter(f, "a", 0), anchorFighter(f, "b", 1))
	b := run(t, p, pvp(7, 120_000), anchorFighter(f, "a", 0), anchorFighter(f, "b", 1))
	if !reflect.DeepEqual(a, b) {
		t.Fatal("replay differs")
	}
	c := run(t, p, pvp(8, 120_000), anchorFighter(f, "a", 0), anchorFighter(f, "b", 1))
	if reflect.DeepEqual(a.Events, c.Events) {
		t.Fatal("another seed gave the same log")
	}
	for _, e := range a.Events {
		if e.At%p.Step != 0 {
			t.Fatalf("event at %d off the %d ms grid", e.At, p.Step)
		}
	}
	if a.Seed != 7 || a.ConfigHash != "cfg-timeline" || a.RuleVersion != "r1" || a.ReplayID == "" {
		t.Fatalf("result identity %+v", a)
	}
}

// 02_requirements/04 §3, DEC-2026-049: two standard anchors trading basic
// attacks; over 10,000 seeds the mean kill time is within 3% of the 34.69 s
// continuous expectation (first hit at time 0).
func TestBasicDuelMeanTTK(t *testing.T) {
	p, f := loadKernel(t)
	var sum float64
	seeds := min(f.TTK.Seeds, ttkSeedLimit)
	for seed := range seeds {
		r := run(t, p, pvp(uint64(seed), 120_000), anchorFighter(f, "a", 0), anchorFighter(f, "b", 1))
		if r.EndReason != EndKill {
			t.Fatalf("seed %d ended by %s", seed, r.EndReason)
		}
		sum += float64(r.Duration) / num.MillisPerSecond
	}
	mean := sum / float64(seeds)
	tol := num.BPS(f.TTK.ToleranceBPS).Float64()
	if math.Abs(mean/f.TTK.ExpectedS-1) > tol {
		t.Fatalf("mean TTK %.3f s, want %.2f s ± %.0f%%", mean, f.TTK.ExpectedS, tol*100)
	}
	t.Logf("mean TTK %.3f s over %d seeds", mean, seeds)
}

func dummy(f kernelFile, id string, side int) Combatant {
	c := anchorFighter(f, id, side)
	c.Panel.Stats[attr.StatHPMax] = attr.StatValue{Stat: attr.StatHPMax, Effective: 1_000_000_000}
	c.BasicAttack = skill.Contract{}
	return c
}

func casts(r Result, id string) []build.SkillID {
	var out []build.SkillID
	for _, e := range r.Events {
		if e.Source == id && e.Kind == EventCommit {
			out = append(out, e.Skill)
		}
	}
	return out
}

// Mana regenerates by MP_REGEN per second; a skill without enough mana is
// skipped and the policy falls through to the next ready skill.
func TestManaShortFallsThrough(t *testing.T) {
	p, f := loadKernel(t)
	c := anchorFighter(f, "a", 0)
	c.Panel.Stats[attr.StatMPMax] = attr.StatValue{Stat: attr.StatMPMax, Effective: 20}
	big := skill.Contract{SkillID: "big", Route: skill.RouteCore, Cooldown: 1000, Cost: 15, Coefficient: 10000, ChargeCount: 1}
	small := skill.Contract{SkillID: "small", Route: skill.RouteCore, Cooldown: 1000, Cost: 5, Coefficient: 10000, ChargeCount: 1}
	c.SkillBar = []skill.Contract{big, small}
	c.Policy = Policy{Kind: PolicyPriority, Priority: []build.SkillID{"big", "small"}}
	r := run(t, p, pvp(1, 3000), c, dummy(f, "d", 1))
	got := casts(r, "a")
	if len(got) < 2 || got[0] != "big" || got[1] != "small" {
		t.Fatalf("casts %v, want big then small", got)
	}
	// 20 × 1.5% = 0.3 MP per second: big (15) is not affordable again within 3 s.
	for _, s := range got[1:] {
		if s == "big" {
			t.Fatalf("big cast without mana: %v", got)
		}
	}
	bd := breakdown(r, "a")
	if bd.ResourceSpent < 20 {
		t.Fatalf("resource spent %d", bd.ResourceSpent)
	}
}

func breakdown(r Result, id string) Breakdown {
	for _, b := range r.Breakdown {
		if b.CombatantID == id {
			return b
		}
	}
	return Breakdown{}
}

// 02_requirements/05 §7.0: a hard control landing during the windup
// interrupts the cast: no effect, half the mana and half the base cooldown.
func TestHardControlInterruptsWindup(t *testing.T) {
	p, f := loadKernel(t)
	a := anchorFighter(f, "a", 0)
	heavy := skill.Contract{SkillID: "heavy", Route: skill.RouteCore, Windup: 1000, CommitAt: 1000, Cooldown: 10000, Cost: 10, Coefficient: 30000, Interruptible: true, ChargeCount: 1}
	a.SkillBar = []skill.Contract{heavy}
	a.Policy = Policy{Kind: PolicyPriority, Priority: []build.SkillID{"heavy"}}
	b := anchorFighter(f, "b", 1)
	stun := skill.Contract{SkillID: "stun", Route: skill.RouteCore, Windup: 200, CommitAt: 200, Cooldown: 20000, Coefficient: 1000, ApplyEffectIDs: []string{"STUN"}, Duration: 1000, ChargeCount: 1}
	b.SkillBar = []skill.Contract{stun}
	b.Policy = Policy{Kind: PolicyPriority, Priority: []build.SkillID{"stun"}}
	r := run(t, p, pvp(3, 3000), a, b)
	var interrupted *Event
	for i, e := range r.Events {
		if e.Kind == EventInterrupt && e.Source == "a" {
			interrupted = &r.Events[i]
			break
		}
	}
	if interrupted == nil || interrupted.At != 200 || interrupted.Skill != "heavy" || interrupted.Note != combat.ReasonInterruptPower {
		t.Fatalf("interrupt event %+v", interrupted)
	}
	for _, e := range r.Events {
		if e.Source == "a" && e.Skill == "heavy" && e.Kind == EventHit {
			t.Fatal("interrupted skill still hit")
		}
	}
	if bd := breakdown(r, "a"); bd.ResourceSpent != 5 {
		t.Fatalf("mana spent %d, want half of 10", bd.ResourceSpent)
	}
	if got := casts(r, "a"); len(got) > 0 && got[0] == "heavy" {
		t.Fatalf("heavy committed again before its half cooldown: %v", got)
	}
}

// An interrupt judgement that fails (here: a contract with a negative
// cooldown reaching combat.Interrupt) ends the run with that error instead
// of being read as "not interrupted".
func TestInterruptErrorPropagates(t *testing.T) {
	p, f := loadKernel(t)
	a := anchorFighter(f, "a", 0)
	a.SkillBar = []skill.Contract{{SkillID: "heavy", Route: skill.RouteCore, Windup: 1000, CommitAt: 1000, Cooldown: -1, Cost: 10, Coefficient: 30000, Interruptible: true, ChargeCount: 1}}
	a.Policy = Policy{Kind: PolicyPriority, Priority: []build.SkillID{"heavy"}}
	b := anchorFighter(f, "b", 1)
	b.SkillBar = []skill.Contract{{SkillID: "stun", Route: skill.RouteCore, Windup: 200, CommitAt: 200, Cooldown: 20000, Coefficient: 1000, ApplyEffectIDs: []string{"STUN"}, Duration: 1000, ChargeCount: 1}}
	b.Policy = Policy{Kind: PolicyPriority, Priority: []build.SkillID{"stun"}}
	r, err := Run(p, pvp(3, 3000), []Combatant{a, b})
	if !errors.Is(err, combat.ErrInvalidInput) {
		t.Fatalf("interrupt failure not returned: err=%v, %d events", err, len(r.Events))
	}
}

// A run past the time limit ends by timeout and says so.
func TestTimeout(t *testing.T) {
	p, f := loadKernel(t)
	r := run(t, p, pvp(1, 10_000), dummy(f, "a", 0), dummy(f, "b", 1))
	if r.EndReason != EndTimeout || r.Duration != 10_000 || r.WinnerSide != -1 {
		t.Fatalf("timeout result %+v", r)
	}
}

// Same-instant events follow the P0-A06 order key.
func TestEventOrderFollowsOrderKey(t *testing.T) {
	p, f := loadKernel(t)
	r := run(t, p, pvp(11, 120_000), anchorFighter(f, "a", 0), anchorFighter(f, "b", 1))
	for i := 1; i < len(r.Events); i++ {
		if combat.CompareOrder(OrderKeyOf(r.Events[i-1]), OrderKeyOf(r.Events[i])) > 0 {
			t.Fatalf("events %d and %d out of order: %+v %+v", i-1, i, r.Events[i-1], r.Events[i])
		}
	}
}

// BenchmarkDuel120s: two combatants for 120 s; P0-A13 budget 2 ms.
func BenchmarkDuel120s(b *testing.B) {
	p, f := loadKernel(b)
	x, y := dummy(f, "a", 0), dummy(f, "b", 1)
	x.BasicAttack, y.BasicAttack = anchorFighter(f, "a", 0).BasicAttack, anchorFighter(f, "b", 1).BasicAttack
	sc := pvp(5, 120_000)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Run(p, sc, []Combatant{x, y}); err != nil {
			b.Fatal(err)
		}
	}
}
