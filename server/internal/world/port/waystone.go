package port

import "context"

// WaystoneActivation is one waystone activation (P2-A15; 02_requirements/24
// §6.1: the first arrival on foot at a camp activates its waystone and
// opens teleporting there). The B line records it per character
// permanently in one transaction (P2-B12, world/landmarks); a repeated
// activation writes nothing again and returns the first result.
type WaystoneActivation struct {
	Character CharacterID
	// RequestID is the idempotency key (built from the character and the
	// waystone, so every later walk-in is the same request).
	RequestID  string
	LandmarkID string
	Map        MapID
}

// WaystoneResult is a committed activation; FirstActivation: the waystone
// had not been activated before.
type WaystoneResult struct {
	FirstActivation bool
}

// WaystoneActivator is the B line's waystone transaction as the world uses
// it (declared here, implemented by the B line, wired in
// cmd/shj-gameserver). The world calls it outside every map loop; it may
// block until the transaction ends or ctx does.
type WaystoneActivator interface {
	ActivateWaystone(ctx context.Context, a WaystoneActivation) (WaystoneResult, error)
}
