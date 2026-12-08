package port

import (
	"context"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Relocation is one position transaction (P2-S04 位置类事务): the B line
// commits, in one database transaction, the character's current map and
// landing point (and, for a teleport, the fee) and records To as reached
// when the character never was there (map fog and waystone discovery,
// P2-A14/A15). The world runs the handoff only after it committed.
type Relocation struct {
	Character CharacterID
	// RequestID is the idempotency key: a resend returns the first result.
	RequestID string
	Reason    pb.MapTransferReason
	From, To  MapID
	// PortalID is the world/portals row of a region exit (empty for other
	// reasons).
	PortalID       string
	PosXMM, PosYMM int32
	// Compensation marks the world's reverse transaction rolling back a
	// committed handoff (ISS-273③); Reason stays the original one. The B
	// line's fee hook charges nothing for it, and the idempotency check
	// compares it with the rest of the content.
	Compensation bool
}

// RelocationResult is a committed relocation. FirstArrival: To had not
// been reached before.
type RelocationResult struct {
	FirstArrival bool
}

// Relocator is the B line's position transaction as the world uses it
// (P2-S04; declared here, implemented by the B line, wired in
// cmd/shj-gameserver). The world calls it outside every map loop, from the
// handoff goroutine; it may block until the transaction ends or ctx does.
// A refusal is an *Error with the code the player is told.
type Relocator interface {
	Relocate(ctx context.Context, r Relocation) (RelocationResult, error)
}
