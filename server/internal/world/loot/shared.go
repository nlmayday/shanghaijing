package loot

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	rloot "github.com/nlmayday/shanghaijing/server/internal/rules/loot"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// sharedPool is a boss death's shared pool (P2-A12b; CONTRACT.md §6): the
// qualified characters of a CONTRIBUTION attribution, ascending, with their
// frozen contributions. The split and the recipient draw are
// rules/loot.SplitShared and rules/loot.PickRecipient; this only maps
// indices back to characters.
type sharedPool struct {
	chars   []int64
	weights []num.BPS
}

// sharedPoolOf returns the shared pool of a, nil for a first-hit
// attribution or one without a qualified character.
func sharedPoolOf(a lootplan.Attribution) *sharedPool {
	if a.Rule != lootplan.RuleContribution || len(a.Eligible) == 0 {
		return nil
	}
	s := &sharedPool{chars: slices.Clone(a.Eligible), weights: make([]num.BPS, len(a.Eligible))}
	for _, p := range a.Participants {
		if i, ok := slices.BinarySearch(s.chars, p.CharacterID); ok {
			s.weights[i] = num.BPS(p.ContributionBPS)
		}
	}
	return s
}

// grants splits the death's spirit stone and cultivation among the pool:
// one grant per qualified character, ascending.
func (s *sharedPool) grants(currency string, stone, cultivation int64) ([]lootplan.Grant, error) {
	st, err := rloot.SplitShared(stone, s.weights)
	if err != nil {
		return nil, fmt.Errorf("split spirit stone: %w", err)
	}
	cu, err := rloot.SplitShared(cultivation, s.weights)
	if err != nil {
		return nil, fmt.Errorf("split cultivation: %w", err)
	}
	out := make([]lootplan.Grant, len(s.chars))
	for i, c := range s.chars {
		out[i] = lootplan.Grant{CharacterID: c, CurrencyID: currency, SpiritStone: st[i], Cultivation: cu[i]}
	}
	return out, nil
}

// pick draws the recipient of the drop seeded at seq and returns it with
// the step for the draw's roll path.
func (s *sharedPool) pick(streams contract.Streams, death lootplan.DeathEventID, seq uint64) (int64, contract.RollStep, error) {
	i, step, err := rloot.PickRecipient(streams, uint64(death), seq, s.weights)
	if err != nil {
		return 0, contract.RollStep{}, fmt.Errorf("recipient at seq %d: %w", seq, err)
	}
	return s.chars[i], step, nil
}

// characterOwner is the drop owner of one character.
func characterOwner(c int64) lootplan.Owner {
	return lootplan.Owner{Kind: lootplan.OwnerCharacter, CharacterID: c}
}
