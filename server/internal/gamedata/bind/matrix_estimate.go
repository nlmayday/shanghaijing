package bind

import (
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// ints reads a list of integers; a missing key or a non-integer element
// fails the binding.
func (r *setReader) ints(key string) []int64 {
	p, ok := r.ps.Params[key]
	if !ok {
		r.miss = append(r.miss, key)
		return nil
	}
	var out []int64
	for _, e := range asList(p.Value) {
		n, isInt := e.(int64)
		if !isInt {
			r.miss = append(r.miss, key)
			return nil
		}
		out = append(out, n)
	}
	return out
}

// bindEstimates reads the 04 §3.1 table cells that carry the complete input
// of the static estimator from COMBAT-MATRIX-V1 estimate.* (anchors shared by
// all cells, then per cell estimate.<cell>.*). Cells are listed by their
// keys; a duel with no entry has no static estimate (ISS-102).
func bindEstimates(r *setReader) []DuelEstimateCell {
	anchorAtk, anchorHP, anchorDef, k := r.int("estimate.anchor_attack"), r.int("estimate.anchor_hp"), r.int("estimate.anchor_defense"), r.int("estimate.k")
	var out []DuelEstimateCell
	for _, name := range r.names("estimate.", ".attacker") {
		key := "estimate." + name
		in := matrix.DuelEstimate{AnchorAttack: anchorAtk, AnchorHP: anchorHP, AnchorDefense: anchorDef, K: k,
			Attack: num.RatioFP(r.int(key + ".attack_fp")), HP: num.RatioFP(r.int(key + ".hp_fp")), Defense: num.RatioFP(r.int(key + ".defense_fp")),
			Pen: num.BPS(r.int(key + ".pen_bps")), CritExpectation: num.RatioFP(r.int(key + ".crit_expectation_fp")), Scene: num.RatioFP(r.int(key + ".scene_fp")),
			CoefPerSecond: num.RatioFP(r.int(key + ".coef_per_second_fp")), Mitigation: num.RatioFP(r.int(key + ".mitigation_fp"))}
		shares, cooldowns := r.ints(key+".shield_hp_bps"), r.ints(key+".shield_cd_ms")
		if len(shares) != len(cooldowns) {
			r.miss = append(r.miss, key+".shield_cd_ms")
			continue
		}
		for i := range shares {
			in.Shields = append(in.Shields, matrix.PeriodicShield{HPShare: num.BPS(shares[i]), Cooldown: num.Millis(cooldowns[i])})
		}
		out = append(out, DuelEstimateCell{Name: name, Attacker: build.ManualID(r.str(key + ".attacker")), Defender: build.ManualID(r.str(key + ".defender")),
			Band: build.Band(strings.ToUpper(r.str(key + ".band"))), End: matrix.BandEnd(strings.ToUpper(r.str(key + ".end"))), Input: in})
	}
	return out
}
