package port

import (
	"context"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// ShopViewer builds a character's view of a shop (P2-B10 他方请求②;
// declared here, the adapter over domain/shop.Viewer is wired in
// cmd/shj-gameserver): offers with their prices, limits, stock and caps,
// and the purchases still within the undo window. access is OK and
// sin_value 0; the world overlays what it judges. It reads the database,
// so the world calls it outside every map loop. An *Error is a definite
// failure with its code (an unknown shop: INTERNAL); any other error is a
// dependency failure.
type ShopViewer interface {
	ShopView(ctx context.Context, c CharacterID, shopID string) (*pb.ShopView, error)
}

// UnavailableShops is the ShopViewer of a world without the B line's
// viewer: every view is UNAVAILABLE, so a request is still answered.
type UnavailableShops struct{}

var _ ShopViewer = UnavailableShops{}

// ShopView implements ShopViewer.
func (UnavailableShops) ShopView(context.Context, CharacterID, string) (*pb.ShopView, error) {
	return nil, Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "shop view: no shop viewer wired")
}
