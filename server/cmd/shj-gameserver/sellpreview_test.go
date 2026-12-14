package main

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/shop"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

type fakeSellPreviews struct {
	character, account int64
	items              []*pb.ItemAmount
	preview            *pb.ShopSellPreview
	err                error
}

func (f *fakeSellPreviews) SellPreview(_ context.Context, character, account int64, items []*pb.ItemAmount) (*pb.ShopSellPreview, error) {
	f.character, f.account, f.items = character, account, items
	return f.preview, f.err
}

// P2-B11 他方请求：世界的出售预览接口经适配交给 shop.Viewer.SellPreview：先按角色查账号，物品原样传；
// 查账号失败与预览错误（数据库）保持普通错误，世界回 UNAVAILABLE。
func TestSellPreviewerAdapter(t *testing.T) {
	want := &pb.ShopSellPreview{EvictCount: 1}
	items := []*pb.ItemAmount{{ItemId: "i1", Amount: 1}}
	f := &fakeSellPreviews{preview: want}
	a := sellPreviews{accounts: fakeAccounts{acct: 5}, previews: f}
	got, err := a.SellPreview(context.Background(), 9, items)
	if err != nil || got != want || f.character != 9 || f.account != 5 || len(f.items) != 1 || f.items[0] != items[0] {
		t.Fatalf("preview %v %v args %d %d %v", got, err, f.character, f.account, f.items)
	}

	var pe *port.Error
	f.err = errors.New("db down")
	if _, err = a.SellPreview(context.Background(), 9, items); err == nil || errors.As(err, &pe) {
		t.Fatalf("db failure %v: want a plain error", err)
	}
	f.err = nil
	bad := sellPreviews{accounts: fakeAccounts{err: errors.New("no row")}, previews: f}
	if _, err = bad.SellPreview(context.Background(), 9, items); err == nil || errors.As(err, &pe) {
		t.Fatalf("account lookup failure %v: want a plain error", err)
	}
	// ISS-306⑥: more pieces than one sale may hold is a definite
	// INVALID_ARGUMENT (the client sells in batches), not UNAVAILABLE.
	f.err = fmt.Errorf("wrapped: %w", shop.ErrTooManyPieces)
	if _, err = a.SellPreview(context.Background(), 9, items); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatalf("too many pieces %v: want INVALID_ARGUMENT", err)
	}
}
