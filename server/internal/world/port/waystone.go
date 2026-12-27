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
	// Plain marks the discovery of an ordinary landmark (P2-S07e,
	// ISS-333②): recorded the same way, but it activates no teleport.
	Plain bool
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

// WaystoneReader lists the waystones a character activated (P2-S07h: the
// waystone entities and the map view show them). The world reads it
// outside every map loop before a join; implemented over the B line's
// landmark_discoveries, wired in cmd/shj-gameserver.
type WaystoneReader interface {
	ActivatedWaystones(ctx context.Context, c CharacterID) ([]string, error)
}
