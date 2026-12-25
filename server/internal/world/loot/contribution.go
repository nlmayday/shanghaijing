package loot

import (
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	rloot "github.com/nlmayday/shanghaijing/server/internal/rules/loot"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Boss contribution (P2-A11; 02_requirements/10 §7). The fight record
// (fights.go) is the ledger; the formula is rules/loot.Contributions.
//
// Handoff to P2-A12b (the consumer; CONTRACT.md §6): when a monster whose
// template has a contribution rule dies, Book.Died freezes the snapshot at
// the death tick into Engagement.Participants — the four parts,
// ContributionBPS, MechanicMark and Qualified of every participant
// (FreezeContribution). The consumer port is the existing Attributor:
// ContributionAttributor reads that frozen snapshot and returns the
// CONTRIBUTION Attribution (Eligible = the qualified, ascending; owner
// NONE). The game server registers it (Planner.WithAttributors,
// world/lootbind.go); the shared pool is assembled in shared.go (P2-A12b).
// DefaultAttributors alone still refuses a boss death (ErrNoAttributor).

// Share is one participant's live contribution, as a hint tells it.
type Share struct {
	Character int64
	BPS       num.BPS
	Eligible  bool
}

// evaluate fills the scratch with monster's participants ascending and
// their totals; false when the fight is unknown or the formula fails.
func (f *Fights) evaluate(monster uint64, p rloot.ContributionParams) (*fight, bool) {
	x, ok := f.m[monster]
	if !ok {
		return nil, false
	}
	f.ids = f.ids[:0]
	for c := range x.parts {
		f.ids = append(f.ids, c)
	}
	slices.Sort(f.ids)
	f.parts, f.shares = f.parts[:0], f.shares[:0]
	for _, c := range f.ids {
		f.parts = append(f.parts, partsOf(x.parts[c].Participant))
		f.shares = append(f.shares, 0)
	}
	return x, rloot.Contributions(p, f.parts, f.shares) == nil
}

func partsOf(q lootplan.Participant) rloot.Parts {
	return rloot.Parts{rloot.PartDamage: q.Damage, rloot.PartHeal: q.Healing, rloot.PartTank: q.Tanking,
		rloot.PartMechanic: q.Mechanic}
}

// HintCadence is when contribution hints go out (ISS-337④, 总指挥
// 2026-12-26: only on a change, at most once per Interval per
// participant, the cadence of ISS-336).
type HintCadence struct {
	Now      int64 // server ms
	Interval int64 // monster/contribution_rules.hint_interval_ms_ref
	Force    bool  // the boss died: everyone, now
}

// Hints appends to dst the participants of monster's fight whose
// contribution hint is due, ascending by character, and records them as
// told. Due at once: a participant never told (it joined), one whose
// eligibility flipped (the mechanic mark or the threshold crossed: the
// flag decides the rare pool, so it is not delayed), everyone when forced
// (the death freeze). Due once Interval has passed since its last hint: a
// participant whose share changed. A change held back leaves the fight
// listed as changed, so the latest share goes out when the interval is
// over even if nothing else happens. No allocation once the scratch has
// grown.
func (f *Fights) Hints(monster uint64, p rloot.ContributionParams, c HintCadence, dst []Share) []Share {
	x, ok := f.evaluate(monster, p)
	if !ok {
		return dst
	}
	pending := false
	for i, ch := range f.ids {
		q := x.parts[ch]
		bps := f.shares[i]
		el := p.Qualifies(bps, q.MechanicMark)
		switch {
		case c.Force, !q.told, q.toldEligible != el:
		case q.toldBPS == int64(bps):
			continue
		case c.Now-q.toldAt < c.Interval:
			pending = true
			continue
		}
		q.told, q.toldEligible, q.toldBPS, q.toldAt = true, el, int64(bps), c.Now
		dst = append(dst, Share{Character: ch, BPS: bps, Eligible: el})
	}
	if pending {
		f.touch(monster, x)
	}
	return dst
}

// FreezeContribution writes the frozen contribution snapshot into parts
// (ascending by character, as Fights.Freeze returns them): every
// participant's ContributionBPS and Qualified (10 §7: total at least the
// threshold, or a key mechanic mark). The input is not modified.
func FreezeContribution(p rloot.ContributionParams, parts []lootplan.Participant) []lootplan.Participant {
	out := slices.Clone(parts)
	rows := make([]rloot.Parts, len(out))
	for i, q := range out {
		rows[i] = partsOf(q)
	}
	shares := make([]num.BPS, len(out))
	if err := rloot.Contributions(p, rows, shares); err != nil {
		return out // invalid inputs: nobody qualifies
	}
	for i := range out {
		out[i].ContributionBPS = int64(shares[i])
		out[i].Qualified = p.Qualifies(shares[i], out[i].MechanicMark)
	}
	return out
}

// ContributionAttributor is the CONTRIBUTION strategy (10 §7, bosses): it
// reads the snapshot frozen at the death (FreezeContribution) — nobody
// owns the death, the qualified participants are eligible. It never
// touches RNG and never changes draw counts.
type ContributionAttributor struct{}

var _ Attributor = ContributionAttributor{}

// Rule implements Attributor.
func (ContributionAttributor) Rule() lootplan.AttributionRule { return lootplan.RuleContribution }

// Attribute implements Attributor.
func (ContributionAttributor) Attribute(e Engagement) (lootplan.Attribution, error) {
	out := lootplan.Attribution{Rule: lootplan.RuleContribution, Owner: lootplan.Owner{Kind: lootplan.OwnerNone},
		Participants: slices.Clone(e.Participants)}
	for _, q := range out.Participants {
		if q.Qualified {
			out.Eligible = append(out.Eligible, q.CharacterID)
		}
	}
	slices.Sort(out.Eligible)
	return out, nil
}
