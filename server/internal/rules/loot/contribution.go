package loot

import (
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Boss contribution (02_requirements/10 §7, P2-A11): a boss death is not
// owned by the first hit. Each character's total contribution is
//
//	total_i = Σ_k w_k × s_ik / S_k  ÷  Σ_{k: S_k > 0} w_k
//
// over the four parts k (damage, healing, tanking, mechanic): s_ik is the
// character's part, S_k the eligible players' total of that part, w_k its
// weight. A part nobody has (S_k = 0) drops out and its weight goes to the
// others in proportion (the divisor). Every share is floored in basis
// points (the design writes no rounding; flooring never lifts a character
// over the threshold). A total below MinTotal does not qualify for the
// rare shared pool unless a key mechanic marked the character.

// ErrContribution: invalid contribution parameters or inputs.
var ErrContribution = errors.New("loot: invalid contribution")

// Contribution parts, in the order of ContributionParams.Weights.
const (
	PartDamage = iota
	PartHeal
	PartTank
	PartMechanic
	PartCount
)

// Parts are one character's four contribution parts: effective HP damage
// on the boss, effective healing of the fight's participants, effective
// damage taken from the boss and mechanic actions.
type Parts [PartCount]int64

// ContributionParams are a contribution rule's weights (summing to 100%)
// and the qualification threshold (monster/contribution_rules).
type ContributionParams struct {
	Weights  [PartCount]num.BPS
	MinTotal num.BPS
}

// Validate rejects weights that are negative or do not sum to 100%, and a
// threshold outside [0, 100%].
func (p ContributionParams) Validate() error {
	var sum num.BPS
	for _, w := range p.Weights {
		if w < 0 {
			return fmt.Errorf("%w: weight %d", ErrContribution, w)
		}
		sum += w
	}
	if sum != num.BPSScale || p.MinTotal < 0 || p.MinTotal > num.BPSScale {
		return fmt.Errorf("%w: weights %v (sum %d), threshold %d", ErrContribution, p.Weights, sum, p.MinTotal)
	}
	return nil
}

// Qualifies reports whether a total (or a key mechanic mark) qualifies for
// the rare shared pool (10 §7: below the threshold does not).
func (p ContributionParams) Qualifies(total num.BPS, mark bool) bool {
	return mark || total >= p.MinTotal
}

// Contributions writes each character's total of parts into out (same
// length or longer). It allocates nothing.
func Contributions(p ContributionParams, parts []Parts, out []num.BPS) error {
	if len(out) < len(parts) {
		return fmt.Errorf("%w: %d outputs for %d characters", ErrContribution, len(out), len(parts))
	}
	var totals Parts
	for _, ps := range parts {
		for k, v := range ps {
			if v < 0 {
				return fmt.Errorf("%w: negative part %d", ErrContribution, v)
			}
			s, err := num.SafeAdd(totals[k], v)
			if err != nil {
				return fmt.Errorf("%w: part %d total: %w", ErrContribution, k, err)
			}
			totals[k] = s
		}
	}
	var present int64
	for k, s := range totals {
		if s > 0 {
			present += int64(p.Weights[k])
		}
	}
	for i, ps := range parts {
		out[i] = 0
		if present == 0 {
			continue
		}
		var raw int64 // weighted shares, bps × bps
		for k, s := range totals {
			if s == 0 {
				continue
			}
			v, err := num.MulDiv(ps[k], int64(p.Weights[k])*num.BPSScale, s, num.Floor)
			if err != nil {
				return fmt.Errorf("%w: share: %w", ErrContribution, err)
			}
			raw += v
		}
		q, err := num.DivFloor(raw, present)
		if err != nil {
			return fmt.Errorf("%w: total: %w", ErrContribution, err)
		}
		out[i] = num.BPS(q)
	}
	return nil
}
