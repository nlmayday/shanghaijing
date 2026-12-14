package port

import (
	"context"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// SellPreviewer prices the pieces a character ticked for sale at a
// buyback NPC (P2-B11 他方请求; declared here, the adapter over
// domain/shop.Viewer.SellPreview is wired in cmd/shj-gameserver): per line
// the unit price or why the NPC does not take it, the total, and the
// buyback list's count, limit and evict_count (DEC-2026-155). An unknown or
// foreign item is a NOT_BUYABLE line, not an error. It reads the database,
// so the world calls it outside every map loop. An *Error is a definite
// failure with its code; any other error is a dependency failure.
type SellPreviewer interface {
	SellPreview(ctx context.Context, c CharacterID, items []*pb.ItemAmount) (*pb.ShopSellPreview, error)
}

// UnavailableSellPreviews is the SellPreviewer of a world without the B
// line's viewer: every preview is UNAVAILABLE, so a request is still
// answered.
type UnavailableSellPreviews struct{}

var _ SellPreviewer = UnavailableSellPreviews{}

// SellPreview implements SellPreviewer.
func (UnavailableSellPreviews) SellPreview(context.Context, CharacterID, []*pb.ItemAmount) (*pb.ShopSellPreview, error) {
	return nil, Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "sell preview: no previewer wired")
}
