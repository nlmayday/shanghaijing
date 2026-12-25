package loot

import "github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"

// FirstHit is the FIRST_HIT strategy (10 §7, normal, rare and elite
// monsters): the death belongs to the effective first-hit owner frozen at
// the death; only the owner (or, from P4, the owning party's members who
// acted) qualifies. It never touches RNG and never changes draw counts.
type FirstHit struct{}

var _ Attributor = FirstHit{}

// Rule implements Attributor.
func (FirstHit) Rule() lootplan.AttributionRule { return lootplan.RuleFirstHit }

// Attribute implements Attributor.
func (FirstHit) Attribute(e Engagement) (lootplan.Attribution, error) {
	out := lootplan.Attribution{Rule: lootplan.RuleFirstHit, Owner: e.FirstHit,
		Participants: make([]lootplan.Participant, len(e.Participants))}
	for i, p := range e.Participants {
		p.Qualified = qualifies(e.FirstHit, p)
		out.Participants[i] = p
		if p.Qualified {
			out.Eligible = append(out.Eligible, p.CharacterID)
		}
	}
	return out, nil
}

func qualifies(o lootplan.Owner, p lootplan.Participant) bool {
	switch o.Kind {
	case lootplan.OwnerCharacter:
		return p.CharacterID == o.CharacterID
	case lootplan.OwnerParty:
		return p.PartyID == o.PartyID
	}
	return false
}

// DefaultAttributors are the planner's default strategies: FIRST_HIT only.
// The game server adds CONTRIBUTION (P2-A12b, world/lootbind.go).
func DefaultAttributors() Attributors {
	return Attributors{lootplan.RuleFirstHit: FirstHit{}}
}
