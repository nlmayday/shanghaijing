package main

import (
	"context"
	"fmt"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// sellPreviewBuilder is domain/shop.Viewer's sell preview.
type sellPreviewBuilder interface {
	SellPreview(ctx context.Context, character, account int64, items []*pb.ItemAmount) (*pb.ShopSellPreview, error)
}

// sellPreviews adapts the B line's sell preview to the world's
// port.SellPreviewer (P2-B11 他方请求): it looks the account up and prices
// the items. Unknown or foreign items are NOT_BUYABLE lines, not errors,
// so every error here (the lookup, the database) stays plain: the world
// answers UNAVAILABLE.
type sellPreviews struct {
	accounts refundAccounts
	previews sellPreviewBuilder
}

var _ port.SellPreviewer = sellPreviews{}

// SellPreview implements port.SellPreviewer.
func (v sellPreviews) SellPreview(ctx context.Context, c port.CharacterID, items []*pb.ItemAmount) (*pb.ShopSellPreview, error) {
	acct, err := v.accounts.AccountOf(ctx, int64(c))
	if err != nil {
		return nil, fmt.Errorf("sell preview: account of character %d: %w", c, err)
	}
	preview, err := v.previews.SellPreview(ctx, int64(c), acct, items)
	if err != nil {
		return nil, fmt.Errorf("sell preview: character %d: %w", c, err)
	}
	return preview, nil
}
