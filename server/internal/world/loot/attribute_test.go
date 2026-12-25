package loot

import (
	"errors"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
)

// The defaults register FIRST_HIT only; the game server adds CONTRIBUTION.
func TestDefaultAttributorsFirstHitOnly(t *testing.T) {
	a := DefaultAttributors()
	if at, err := a.For(lootplan.RuleFirstHit); err != nil || at.Rule() != lootplan.RuleFirstHit {
		t.Fatalf("FIRST_HIT: %v, %v", at, err)
	}
	if _, err := a.For(lootplan.RuleContribution); !errors.Is(err, ErrNoAttributor) {
		t.Fatalf("CONTRIBUTION: err = %v, want ErrNoAttributor", err)
	}
}

// Normal, rare and elite deaths belong to the effective first attacker
// (10 §7): only the owner qualifies; others who hit are recorded but not
// eligible.
func TestFirstHitAttribution(t *testing.T) {
	e := Engagement{FirstHit: owner(300), Participants: []lootplan.Participant{
		{CharacterID: 100, Damage: 50}, {CharacterID: 300, Damage: 10},
	}}
	got, err := FirstHit{}.Attribute(e)
	if err != nil {
		t.Fatal(err)
	}
	if got.Rule != lootplan.RuleFirstHit || got.Owner != owner(300) || !slices.Equal(got.Eligible, []int64{300}) {
		t.Fatalf("attribution = %+v", got)
	}
	if got.Participants[0].Qualified || !got.Participants[1].Qualified {
		t.Fatalf("qualification = %+v", got.Participants)
	}
	if e.Participants[1].Qualified {
		t.Fatal("the engagement was mutated")
	}
}

// The planner picks the strategy by the profile's ownership: a
// CONTRIBUTION profile has no default strategy (the game server registers
// it, P2-A12b) and is refused, never planned as first hit.
func TestPlannerPicksStrategyByOwnership(t *testing.T) {
	_, r := repoConfig(t)
	e := engagement(9, "region_boss", 1)
	if _, err := NewPlanner(r).Plan(freeze(t, r, e)); !errors.Is(err, ErrNoAttributor) {
		t.Fatalf("region boss: err = %v, want ErrNoAttributor", err)
	}
	e = engagement(9, "loot_profile_p1_none", 1)
	if _, err := Freeze(r, e, nil); !errors.Is(err, ErrNoProfile) {
		t.Fatalf("empty placeholder: err = %v, want ErrNoProfile", err)
	}
}

// Released or never taken: nobody owns the death and nothing is eligible.
func TestFirstHitNoOwner(t *testing.T) {
	got, err := FirstHit{}.Attribute(Engagement{FirstHit: noOwner, Participants: []lootplan.Participant{{CharacterID: 100}}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Owner != noOwner || len(got.Eligible) != 0 || got.Participants[0].Qualified {
		t.Fatalf("attribution = %+v", got)
	}
}
