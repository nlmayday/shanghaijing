package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/domain/shop"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// shopViewBuilder is domain/shop.Viewer.
type shopViewBuilder interface {
	View(ctx context.Context, character, account int64, shopID string) (*pb.ShopView, error)
}

// shopViews adapts the B line's shop view to the world's port.ShopViewer
// (P2-B10 他方请求②): it looks the account up and builds the view. The
// world asks only with the SHOP services of its own NPCs, so an unknown
// shop is a configuration mismatch: a definite INTERNAL failure. A failed
// lookup and other errors (the database) stay plain.
type shopViews struct {
	accounts refundAccounts
	viewer   shopViewBuilder
	// sells is the sell preview over the same viewer (P2-B11 他方请求).
	sells sellPreviews
}

var _ port.ShopViewer = shopViews{}

// ShopView implements port.ShopViewer.
func (v shopViews) ShopView(ctx context.Context, c port.CharacterID, shopID string) (*pb.ShopView, error) {
	acct, err := v.accounts.AccountOf(ctx, int64(c))
	if err != nil {
		return nil, fmt.Errorf("shop view: account of character %d: %w", c, err)
	}
	view, err := v.viewer.View(ctx, int64(c), acct, shopID)
	if errors.Is(err, shop.ErrUnknownShop) {
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_INTERNAL, "shop view: %v", err)
	}
	return view, err
}
