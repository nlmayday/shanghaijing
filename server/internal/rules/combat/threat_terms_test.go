package combat

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// P2-A06 (02_requirements/10 §4): H = 有效生命伤害 + 0.5×有效治疗 +
// 0.25×有效承伤 + 技能固定仇恨, in ThreatScale units. The weights come
// from ThreatParams (WORLD-RUNTIME-V1), never from code.
var termThreat = ThreatParams{DecayBPS: 200, DecayInterval: 1000, SwitchBPS: 1000, HealBPS: 5000, TakenBPS: 2500}

// A hit's threat is its effective HP damage times the class's hit factor
// (镇岳 ×3); factor 0 counts as 1, floor on the scaled value.
func TestThreatOfHitFactor(t *testing.T) {
	cases := []struct {
		hp     int64
		factor num.RatioFP
		want   int64
	}{
		{106, 10000, 106 * ThreatScale},
		{106, 30000, 3 * 106 * ThreatScale},
		{106, 0, 106 * ThreatScale},
		{-5, 30000, 0},
		{1, 15001, 1500}, // 1000 × 1.5001 = 1500.1 → 1500
	}
	for _, c := range cases {
		if got := ThreatOfHit(c.hp, c.factor); got != c.want {
			t.Errorf("ThreatOfHit(%d, %d) = %d, want %d", c.hp, c.factor, got, c.want)
		}
	}
}

// Half of the effective heal, a quarter of the effective damage taken;
// nothing for zero or negative amounts.
func TestThreatOfHealAndTaken(t *testing.T) {
	if got := ThreatOfHeal(termThreat, 101); got != 50_500 {
		t.Fatalf("heal 101 → %d, want 50500", got)
	}
	if got := ThreatOfTaken(termThreat, 101); got != 25_250 {
		t.Fatalf("taken 101 → %d, want 25250", got)
	}
	if ThreatOfHeal(termThreat, 0) != 0 || ThreatOfTaken(termThreat, -3) != 0 {
		t.Fatal("no amount made threat")
	}
}

// The fixed threat of a row with coefficient c is floor(top × c): 镇岳击's
// 20% of the target's current highest threat. It is never multiplied.
func TestFixedThreat(t *testing.T) {
	if got := FixedThreat(123_457, 2000); got != 24_691 {
		t.Fatalf("fixed threat %d, want 24691", got)
	}
	if FixedThreat(0, 2000) != 0 || FixedThreat(-1, 2000) != 0 {
		t.Fatal("no top threat made fixed threat")
	}
}

// Heal and taken weights are ratios in [0, 100%].
func TestThreatWeightsValidate(t *testing.T) {
	if err := termThreat.Validate(); err != nil {
		t.Fatal(err)
	}
	bad := termThreat
	bad.HealBPS = 10001
	if bad.Validate() == nil {
		t.Fatal("heal weight above 100% accepted")
	}
	bad = termThreat
	bad.TakenBPS = -1
	if bad.Validate() == nil {
		t.Fatal("negative taken weight accepted")
	}
}

// Damage sharing (05 §4.3 转移 step): the target keeps the share the
// TRANSFER ratio does not take; the transferred part is floor(final ×
// ratio) and leaves before shields and HP.
func TestApplyDamageTransfers(t *testing.T) {
	p := Params{FormulaVersion: "v", ConfigHash: "h"}
	hit := HitResult{Raw: 400, Final: 401}
	st := TargetState{HP: 1000, Shields: []Shield{{ID: "s", Kind: "s", Remaining: 50, ExpiresAt: 10}}, TransferBPS: 2500}
	got, err := ApplyDamage(p, hit, st)
	if err != nil {
		t.Fatal(err)
	}
	if got.Transferred != 100 || got.Shielded != 50 || got.HPDamage != 251 || got.Target.HP != 749 {
		t.Fatalf("transferred %d shielded %d hp %d after %d", got.Transferred, got.Shielded, got.HPDamage, got.Target.HP)
	}
	if got.Steps[0].Step != StepTransfer || got.Steps[0].Value != 301 {
		t.Fatalf("transfer step %+v", got.Steps[0])
	}
	if got.Target.TransferBPS != 0 {
		t.Fatal("the transfer ratio leaked into the state after the hit")
	}
}

// Transferred damage lands on the protector as a hit of its own that is
// not transferred again (02_requirements/04 §6.2 承山护: 转移伤害不可再次转移),
// not blocked and not a crit.
func TestTransferHitIsNotTransferredAgain(t *testing.T) {
	p := Params{FormulaVersion: "v", ConfigHash: "h"}
	h := TransferHit(p, 100, nil)
	if h.Final != 100 || h.Raw != 100 || h.Blocked || h.Critical || h.Steps[0].Step != StepTransfer {
		t.Fatalf("transfer hit %+v", h)
	}
	got, err := ApplyDamage(p, h, TargetState{HP: 500, TransferBPS: 2500})
	if err != nil {
		t.Fatal(err)
	}
	if got.Transferred != 0 || got.HPDamage != 100 {
		t.Fatalf("a transferred hit was shared again: %+v", got)
	}
}
