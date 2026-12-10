package port

import (
	"context"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// TalismanRefunder is the B line's refund of a channelled position-transfer
// use as the world uses it (ISS-275①; declared here, the adapter over
// domain/inventory.Refunder is wired in cmd/shj-gameserver). A 归营符's
// ITEM_USE commits before its position transaction; whenever the talisman
// was spent but the player did not reach the camp (ISS-275① 补充) the
// world refunds one through it, outside every map loop, with the reason:
// RELOCATE_FAILED (the position transaction refused, or unknown and the
// player not moved), DEATH (dead before the position transaction),
// LEFT_MAP (left the map, a disconnect included, before the use
// committed) or CAMP_UNAVAILABLE (no camp landing point when it did).
//
// The refund's request ID is derived from useRequestID by the B line, so a
// resend of the same call is the same request and returns the stored
// result, whatever its reason (the ledger keeps the first). The result is
// the asset result (SUCCESS, or REJECTED with its
// code: BAG_FULL when nothing takes the piece back, already audited by
// the kernel); UNKNOWN, a nil result or an error that is not an *Error
// leave the outcome unknown (the world resends); an *Error is a definite
// failure.
type TalismanRefunder interface {
	RefundTalisman(ctx context.Context, c CharacterID, useRequestID string, reason pb.RefundReason) (*pb.AssetCommandResult, error)
}
