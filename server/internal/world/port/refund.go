package port

import (
	"context"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// TalismanRefunder is the B line's refund of a channelled position-transfer
// use as the world uses it (ISS-275①; declared here, the adapter over
// domain/inventory.Refunder is wired in cmd/shj-gameserver). A 归营符's
// ITEM_USE commits before its position transaction; when that transaction
// is then refused, or stays unknown and the player is not moved, the world
// refunds one talisman through it, outside every map loop.
//
// The refund's request ID is derived from useRequestID by the B line, so a
// resend of the same call is the same request and returns the stored
// result. The result is the asset result (SUCCESS, or REJECTED with its
// code: BAG_FULL when nothing takes the piece back, already audited by
// the kernel); UNKNOWN, a nil result or an error that is not an *Error
// leave the outcome unknown (the world resends); an *Error is a definite
// failure.
type TalismanRefunder interface {
	RefundTalisman(ctx context.Context, c CharacterID, useRequestID string) (*pb.AssetCommandResult, error)
}
