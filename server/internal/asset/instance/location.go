package instance

import "fmt"

// Location is an item instance location (05_technology/02 §3), stored in
// items.location with the same names as ItemLocation without its prefix.
type Location string

// Locations, all eighteen of §3. Only part of them are reachable in P2; the
// others get edges when their phases land.
const (
	LocGround             Location = "GROUND"
	LocBag                Location = "BAG"
	LocEquipped           Location = "EQUIPPED"
	LocCharWarehouse      Location = "CHAR_WAREHOUSE"
	LocAccountWarehouse   Location = "ACCOUNT_WAREHOUSE"
	LocMailEscrow         Location = "MAIL_ESCROW"
	LocMarketEscrow       Location = "MARKET_ESCROW"
	LocDirectTradeEscrow  Location = "DIRECT_TRADE_ESCROW"
	LocGuildWarehouse     Location = "GUILD_WAREHOUSE"
	LocPartyLootEscrow    Location = "PARTY_LOOT_ESCROW"
	LocNPCBuybackEscrow   Location = "NPC_BUYBACK_ESCROW"
	LocPendingClaim       Location = "PENDING_CLAIM"
	LocCraftEscrow        Location = "CRAFT_ESCROW"
	LocRiskEscrow         Location = "RISK_ESCROW"
	LocBreakthroughEscrow Location = "BREAKTHROUGH_ESCROW"
	LocGMIsolation        Location = "GM_ISOLATION"
	LocConsumed           Location = "CONSUMED"
	LocDestroyed          Location = "DESTROYED"
)

var knownLocations = map[Location]bool{
	LocGround: true, LocBag: true, LocEquipped: true, LocCharWarehouse: true, LocAccountWarehouse: true,
	LocMailEscrow: true, LocMarketEscrow: true, LocDirectTradeEscrow: true, LocGuildWarehouse: true,
	LocPartyLootEscrow: true, LocNPCBuybackEscrow: true, LocPendingClaim: true, LocCraftEscrow: true,
	LocRiskEscrow: true, LocBreakthroughEscrow: true, LocGMIsolation: true, LocConsumed: true, LocDestroyed: true,
}

// creatable are the locations a new instance may first appear in during
// P2: a kill drop on the ground, a shop, quest or tutorial grant in the bag,
// a reward that did not fit in the pending claim box (15 §5, §6.4).
var creatable = map[Location]bool{LocGround: true, LocBag: true, LocPendingClaim: true}

// edges are the registered location changes (15 §5: ground → bag → equipped,
// warehouses, escrows → consumed or destroyed). Only the P2 entries are
// here — pickup, bag slots, equip, warehouses, NPC buyback, pending claims,
// use and discard, ground expiry, buyback expiry. Market, trade, mail, guild,
// party, craft, risk, breakthrough and GM isolation edges are added by the
// tasks that open them. Anything not listed is refused.
var edges = map[Location]map[Location]bool{
	// GROUND → PENDING_CLAIM: only the tutorial weapon claimed at its
	// ground expiry with a full bag (ISS-331, 14 §7.2); a natural drop stays
	// on the ground until it expires (05_technology/02 §5.1).
	LocGround:           {LocBag: true, LocDestroyed: true, LocPendingClaim: true},
	LocBag:              {LocBag: true, LocEquipped: true, LocCharWarehouse: true, LocAccountWarehouse: true, LocNPCBuybackEscrow: true, LocConsumed: true, LocDestroyed: true},
	LocEquipped:         {LocBag: true},
	LocCharWarehouse:    {LocCharWarehouse: true, LocBag: true},
	LocAccountWarehouse: {LocAccountWarehouse: true, LocBag: true},
	LocNPCBuybackEscrow: {LocBag: true, LocDestroyed: true},
	LocPendingClaim:     {LocBag: true},
}

// ParseLocation accepts only the eighteen names of §3. An unknown value is
// an error and never defaults to the bag (TX-014).
func ParseLocation(s string) (Location, error) {
	l := Location(s)
	if !l.Known() {
		return "", fmt.Errorf("%w: %q", ErrUnknownLocation, s)
	}
	return l, nil
}

// Known reports whether l is one of the eighteen locations.
func (l Location) Known() bool { return knownLocations[l] }

// Terminal reports CONSUMED and DESTROYED (§3 invariant 2).
func (l Location) Terminal() bool { return l == LocConsumed || l == LocDestroyed }

// InContainer reports the locations that sit in a container slot.
func (l Location) InContainer() bool {
	switch l {
	case LocBag, LocEquipped, LocCharWarehouse, LocAccountWarehouse, LocGuildWarehouse:
		return true
	}
	return false
}

// AllowedCreate checks where a new instance may first appear.
func AllowedCreate(at Location) error {
	if !at.Known() {
		return fmt.Errorf("%w: %q", ErrUnknownLocation, at)
	}
	if !creatable[at] {
		return fmt.Errorf("%w: create at %s", ErrEdgeNotAllowed, at)
	}
	return nil
}

// AllowedMove checks one location change against the registered edges. An
// unknown location on either side, a terminal source and an unregistered
// edge are three different errors.
func AllowedMove(from, to Location) error {
	if !from.Known() || !to.Known() {
		return fmt.Errorf("%w: %q -> %q", ErrUnknownLocation, from, to)
	}
	if from.Terminal() {
		return fmt.Errorf("%w: %s", ErrTerminal, from)
	}
	if !edges[from][to] {
		return fmt.Errorf("%w: %s -> %s", ErrEdgeNotAllowed, from, to)
	}
	return nil
}
