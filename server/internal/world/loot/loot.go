// Package loot turns a monster death into a kill settlement plan and runs
// the ground drop state machine in the map loop (P2-A12a, P2-A12b, P2-A13).
// The contract is CONTRACT.md in this directory (P2-S05). This file holds
// only the contract's world-side extension point and stubs; the planner
// and the state machine are the A line's.
package loot

import (
	"context"
	"errors"
	"maps"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// ErrNoAttributor: no strategy is registered for a loot profile's
// ownership rule.
var ErrNoAttributor = errors.New("loot: no attributor for ownership rule")

// Engagement is what the map loop recorded about a monster's fight up to
// its death, frozen at the death tick (10 §8 step 1). FIRST_HIT reads the
// current owner (effective first attacker and its last qualifying action,
// 10 §7); CONTRIBUTION reads the contribution ledger (A11).
type Engagement struct {
	Death          lootplan.DeathEventID
	Source         lootplan.Source
	KilledAtUnixMs int64
	// FirstHit is the current effective first-hit owner (NONE when the
	// ownership was released or never taken).
	FirstHit lootplan.Owner
	// Participants: every character that acted on the monster in this fight,
	// ascending by character ID, with action times and contribution parts.
	Participants []lootplan.Participant
}

// Attributor is one ownership strategy (CONTRACT.md §6). It decides the
// owner and the eligible participants; draw counts never depend on it, and
// it never touches RNG. A12a registers FIRST_HIT; A12b adds CONTRIBUTION
// without changing this interface, the plan, P2-B06 or P2-A13.
type Attributor interface {
	Rule() lootplan.AttributionRule
	Attribute(e Engagement) (lootplan.Attribution, error)
}

// Attributors maps an ownership rule (loot/loot_profiles.ownership) to its
// strategy. The planner looks the rule up from the monster's loot profile;
// it never branches on tier or monster ID.
type Attributors map[lootplan.AttributionRule]Attributor

// For returns the strategy for rule, ErrNoAttributor when none is
// registered.
func (a Attributors) For(rule lootplan.AttributionRule) (Attributor, error) {
	at, ok := a[rule]
	if !ok {
		return nil, ErrNoAttributor
	}
	return at, nil
}

// With returns a copy of a with at registered for its rule; a itself is
// not changed (the game server adds CONTRIBUTION to DefaultAttributors).
func (a Attributors) With(at Attributor) Attributors {
	out := make(Attributors, len(a)+1)
	maps.Copy(out, a)
	out[at.Rule()] = at
	return out
}

// Unavailable is the stub B-line implementation used until P2-B06 lands:
// every call is refused with UNAVAILABLE, so a plan is cancelled and a
// pickup is answered without touching assets.
type Unavailable struct{}

var (
	_ port.KillSettler = Unavailable{}
	_ port.GroundLoot  = Unavailable{}
)

func unavailable() error {
	return port.Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "kill settlement not wired (P2-B06)")
}

// SettleKill implements port.KillSettler.
func (Unavailable) SettleKill(context.Context, lootplan.Plan) (lootplan.SettleResult, error) {
	return lootplan.SettleResult{}, unavailable()
}

// Pickup implements port.GroundLoot.
func (Unavailable) Pickup(context.Context, lootplan.PickupRequest) (*pb.AssetCommandResult, error) {
	return nil, unavailable()
}

// Expire implements port.GroundLoot.
func (Unavailable) Expire(context.Context, lootplan.ExpireRequest) (lootplan.ExpireResult, error) {
	return lootplan.ExpireResult{}, unavailable()
}

// LiveDrops implements port.GroundLoot.
func (Unavailable) LiveDrops(context.Context, port.MapInstanceID) ([]lootplan.GroundDropRecord, error) {
	return nil, nil
}
