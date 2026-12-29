package sim

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// threatWarmup is the opening window the comparison skips: the first
// seconds are decided by which opener lands first, not by the rotation.
const threatWarmup num.Millis = 5000

// rotationThreat runs manual m's 60 s rotation (the P0 G1 ruler body
// against the dummy) and returns the striker's threat on the dummy at the
// end of every second: hits × the class's skill hit threat factor, half
// its effective healing, a quarter of the effective damage it takes
// (02_requirements/10 §4), decayed each second as the world AI does.
func rotationThreat(t *testing.T, e *CombatEnv, m string, p combat.ThreatParams, factor num.RatioFP) []int64 {
	t.Helper()
	sc, cs, err := e.rotationSetup(runSpec{Kind: kindRotation, Key: m, Seed: runSeed(1, m, 0)})
	if err != nil {
		t.Fatal(err)
	}
	res, err := timeline.Run(e.Kit.Params, sc, cs)
	if err != nil {
		t.Fatal(err)
	}
	var h int64
	var out []int64
	next := num.Millis(num.MillisPerSecond)
	for _, ev := range res.Events {
		for ev.At >= next {
			h = combat.DecayThreat(p, h, 1)
			out = append(out, h)
			next += num.MillisPerSecond
		}
		switch {
		case ev.Kind == timeline.EventHit && ev.Source == "a":
			h += combat.ThreatOfHit(ev.Damage.HPDamage, factor)
		case ev.Kind == timeline.EventHit && ev.Target == "a":
			h += combat.ThreatOfTaken(p, ev.Damage.HPDamage)
		case ev.Kind == timeline.EventHeal && ev.Source == "a":
			h += combat.ThreatOfHeal(p, ev.Heal.Effective)
		}
	}
	return out
}

// P2-A06 acceptance: under the same budget (the G1 ruler body, the same
// dummy, 60 s) the 体修's normal rotation (金刚 zyw_jin) holds more threat
// than the 剑修's damage rotation (杀伐 qmj_sha) at every second after the
// opening and at the end: ×3 on 镇岳 skill hits outweighs the damage gap
// (02_requirements/10 §4).
func TestTankRotationOutThreatsDamageRotation(t *testing.T) {
	s := formalSnapshot(t)
	e := formalCombat(t)
	rt, err := bind.BindWorldRuntime(s)
	if err != nil {
		t.Fatal(err)
	}
	p := combat.ThreatParams{DecayBPS: rt.AggroDecayPerSec, DecayInterval: num.MillisPerSecond, SwitchBPS: rt.AggroHysteresis,
		HealBPS: rt.ThreatHeal, TakenBPS: rt.ThreatTaken}
	factors := map[string]num.RatioFP{}
	for _, row := range s.ActiveRows("class/classes") {
		id, _ := row["class_id"].(string)
		if v, ok := row["skill_hit_threat_factor_fp"].(int64); ok {
			factors[id] = num.RatioFP(v)
		}
	}
	if factors["zyw"] != 3*num.RatioOne || factors["qmj"] != num.RatioOne {
		t.Fatalf("class threat factors %v, want zyw ×3, qmj ×1", factors)
	}
	tank := rotationThreat(t, e, "zyw_jin", p, factors["zyw"])
	dps := rotationThreat(t, e, "qmj_sha", p, factors["qmj"])
	n := min(len(tank), len(dps))
	if n < 59 {
		t.Fatalf("seconds: tank %d, dps %d", len(tank), len(dps))
	}
	for i := int(threatWarmup/num.MillisPerSecond) - 1; i < n; i++ {
		if tank[i] <= dps[i] {
			t.Errorf("second %d: 金刚 threat %d ≤ 杀伐 %d", i+1, tank[i], dps[i])
		}
	}
	t.Logf("threat at 60 s: 金刚 %d, 杀伐 %d (×%.2f)", tank[n-1], dps[n-1], float64(tank[n-1])/float64(dps[n-1]))
}
