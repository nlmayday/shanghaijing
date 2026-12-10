package loot

import (
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	rloot "github.com/nlmayday/shanghaijing/server/internal/rules/loot"
)

// ErrNoProfile: the death's loot profile is not a loot profile (unknown, or
// the empty P1 placeholder).
var ErrNoProfile = errors.New("loot: no loot profile")

// IDSource is platform/id's generator as the planner takes IDs from it.
type IDSource interface {
	Next() id.ID
}

// Death is the frozen death snapshot (10 §8 step 1; CONTRACT.md §1, §4
// step 1): the engagement plus every ID the plan may consume, taken from
// platform/id once. Planning the same Death again gives the same plan.
type Death struct {
	Engagement
	// Luck is the owner's luck value (07 §10.1); AutoBattle marks an
	// auto-battle kill (10 §11). Both are 0/false until those systems land.
	Luck       int64
	AutoBattle bool
	// GenEventIDs: one per equipment draw, then one per soul draw, consumed
	// in draw order (RNG_GEN seeds). DropIDs and ItemIDs: one per equipment
	// draw, then one for the merged material stack.
	GenEventIDs []uint64
	DropIDs     []int64
	ItemIDs     []int64
}

// Freeze takes the death's IDs. The order (drops, items, equipment
// generation events, soul generation events) keeps every equipment and
// material ID independent of the soul step (CONTRACT.md §2).
func Freeze(r Rules, e Engagement, ids IDSource) (Death, error) {
	tp, err := tierProfile(r, e.Source.LootProfileID)
	if err != nil {
		return Death{}, err
	}
	d := Death{Engagement: e}
	n := tp.EquipRolls + 1
	d.DropIDs, d.ItemIDs = take(ids, n), take(ids, n)
	for _, v := range take(ids, tp.EquipRolls+tp.SoulRolls) {
		d.GenEventIDs = append(d.GenEventIDs, uint64(v))
	}
	return d, nil
}

func take(ids IDSource, n int) []int64 {
	out := make([]int64, n)
	for i := range out {
		out[i] = int64(ids.Next())
	}
	return out
}

func tierProfile(r Rules, profile string) (rloot.TierProfile, error) {
	p, ok := r.Profiles[profile]
	if !ok {
		return rloot.TierProfile{}, fmt.Errorf("%w: %q", ErrNoProfile, profile)
	}
	for _, tp := range r.Loot.Tiers {
		if tp.Tier == p.Tier {
			return tp, nil
		}
	}
	return rloot.TierProfile{}, fmt.Errorf("%w: %q has no tier %s", ErrNoProfile, profile, p.Tier)
}
