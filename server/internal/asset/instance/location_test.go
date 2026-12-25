package instance

import (
	"errors"
	"testing"
)

// TX-014: only the eighteen names of 05_technology/02 §3 parse; an unknown
// value is refused and never treated as the bag.
func TestParseLocationRefusesUnknown(t *testing.T) {
	for l := range knownLocations {
		got, err := ParseLocation(string(l))
		if err != nil || got != l {
			t.Errorf("%s: %q %v", l, got, err)
		}
	}
	for _, bad := range []string{"", "BACKPACK", "bag", "SOUL_SLOT", " BAG"} {
		got, err := ParseLocation(bad)
		if !errors.Is(err, ErrUnknownLocation) || got == LocBag {
			t.Errorf("%q: %q %v, want ErrUnknownLocation", bad, got, err)
		}
	}
	if len(knownLocations) != 18 {
		t.Errorf("%d locations, want the 18 of §3", len(knownLocations))
	}
}

// Location changes go only along registered edges; unknown locations on
// either end and terminal sources are refused with distinct errors.
func TestAllowedMoveOnlyRegisteredEdges(t *testing.T) {
	allowed := [][2]Location{
		{LocGround, LocBag}, {LocBag, LocBag}, {LocBag, LocEquipped}, {LocEquipped, LocBag},
		{LocBag, LocCharWarehouse}, {LocCharWarehouse, LocBag}, {LocBag, LocAccountWarehouse},
		{LocAccountWarehouse, LocBag}, {LocBag, LocNPCBuybackEscrow}, {LocNPCBuybackEscrow, LocBag},
		{LocPendingClaim, LocBag}, {LocBag, LocConsumed}, {LocBag, LocDestroyed}, {LocGround, LocDestroyed},
		{LocNPCBuybackEscrow, LocDestroyed},
		// ISS-331: the tutorial weapon claimed at its ground expiry with a
		// full bag goes to the reward stash (14 §7.2; natural drops never do,
		// asset/loot only takes this edge for an owner-only drop).
		{LocGround, LocPendingClaim},
	}
	for _, e := range allowed {
		if err := AllowedMove(e[0], e[1]); err != nil {
			t.Errorf("%s -> %s: %v", e[0], e[1], err)
		}
	}
	refused := [][2]Location{
		{LocGround, LocEquipped}, {LocEquipped, LocGround}, {LocCharWarehouse, LocAccountWarehouse},
		{LocBag, LocMarketEscrow}, {LocPendingClaim, LocEquipped}, {LocEquipped, LocDestroyed},
	}
	for _, e := range refused {
		if err := AllowedMove(e[0], e[1]); !errors.Is(err, ErrEdgeNotAllowed) {
			t.Errorf("%s -> %s: %v, want ErrEdgeNotAllowed", e[0], e[1], err)
		}
	}
	for _, term := range []Location{LocConsumed, LocDestroyed} {
		for _, to := range []Location{LocBag, LocEquipped, LocDestroyed} {
			if err := AllowedMove(term, to); !errors.Is(err, ErrTerminal) {
				t.Errorf("%s -> %s: %v, want ErrTerminal", term, to, err)
			}
		}
	}
	if err := AllowedMove("BACKPACK", LocBag); !errors.Is(err, ErrUnknownLocation) {
		t.Errorf("unknown source: %v", err)
	}
	if err := AllowedMove(LocBag, "BACKPACK"); !errors.Is(err, ErrUnknownLocation) {
		t.Errorf("unknown target: %v", err)
	}
}

// New instances appear only on the ground, in the bag or in the pending
// claim box in P2; never directly equipped, in escrow or terminal.
func TestAllowedCreate(t *testing.T) {
	for _, l := range []Location{LocGround, LocBag, LocPendingClaim} {
		if err := AllowedCreate(l); err != nil {
			t.Errorf("%s: %v", l, err)
		}
	}
	for _, l := range []Location{LocEquipped, LocMarketEscrow, LocConsumed, LocDestroyed} {
		if err := AllowedCreate(l); !errors.Is(err, ErrEdgeNotAllowed) {
			t.Errorf("%s: %v, want ErrEdgeNotAllowed", l, err)
		}
	}
	if err := AllowedCreate("BACKPACK"); !errors.Is(err, ErrUnknownLocation) {
		t.Errorf("unknown: %v", err)
	}
}
