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

type fakeAccounts struct {
	acct int64
	err  error
}

func (f fakeAccounts) AccountOf(context.Context, int64) (int64, error) { return f.acct, f.err }

type fakeShopViews struct {
	character, account int64
	shop               string
	view               *pb.ShopView
	err                error
}

func (f *fakeShopViews) View(_ context.Context, character, account int64, shopID string) (*pb.ShopView, error) {
	f.character, f.account, f.shop = character, account, shopID
	return f.view, f.err
}

// P2-B10 他方请求②：世界的商店视图接口经适配交给 shop.Viewer：先按角色查账号，参数原样传；未知商店
// （shop.ErrUnknownShop：世界只按自己 NPC 的 SHOP 服务问，查不到是配置不一致）映射为 INTERNAL 的确定失败；
// 查账号失败与其他错误（数据库）保持普通错误，世界回 UNAVAILABLE。
func TestShopViewerAdapter(t *testing.T) {
	want := &pb.ShopView{ShopId: "svc_s"}
	f := &fakeShopViews{view: want}
	got, err := shopViews{accounts: fakeAccounts{acct: 5}, viewer: f}.ShopView(context.Background(), 9, "svc_s")
	if err != nil || got != want || f.character != 9 || f.account != 5 || f.shop != "svc_s" {
		t.Fatalf("view %v %v args %d %d %q", got, err, f.character, f.account, f.shop)
	}

	f.err = fmt.Errorf("%w: %q", shop.ErrUnknownShop, "svc_s")
	_, err = shopViews{accounts: fakeAccounts{acct: 5}, viewer: f}.ShopView(context.Background(), 9, "svc_s")
	var pe *port.Error
	if !errors.As(err, &pe) || port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_INTERNAL {
		t.Fatalf("unknown shop %v: want a *port.Error INTERNAL", err)
	}

	f.err = errors.New("db down")
	if _, err = (shopViews{accounts: fakeAccounts{acct: 5}, viewer: f}).ShopView(context.Background(), 9, "svc_s"); err == nil || errors.As(err, &pe) {
		t.Fatalf("db failure %v: want a plain error", err)
	}
	f.err = nil
	if _, err = (shopViews{accounts: fakeAccounts{err: errors.New("no row")}, viewer: f}).ShopView(context.Background(), 9, "svc_s"); err == nil || errors.As(err, &pe) {
		t.Fatalf("account lookup failure %v: want a plain error", err)
	}
}
