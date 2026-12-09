package main

import (
	"context"
	"errors"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

type fakeAccountOf struct {
	acct int64
	err  error
}

func (f fakeAccountOf) AccountOf(context.Context, int64) (int64, error) { return f.acct, f.err }

type refundArgs struct {
	character, account int64
	use                string
	reason             pb.RefundReason
}

type fakeChannelled struct {
	got []refundArgs
	err error
}

func (f *fakeChannelled) RefundChannelledUse(_ context.Context, character, account int64, use string,
	reason pb.RefundReason) (*pb.AssetCommandResult, error) {
	f.got = append(f.got, refundArgs{character, account, use, reason})
	if f.err != nil {
		return nil, f.err
	}
	return &pb.AssetCommandResult{Result: pb.AssetResult_ASSET_RESULT_SUCCESS}, nil
}

// ISS-275①：世界的退还接口经适配交给 inventory.Refunder：账号由角色查出；查账号失败是结果未知
// （普通错误，世界重发）；Refunder 的错误只有请求格式错，是确定失败（*port.Error）。
// ISS-275① 补充：世界接口改签名之前，这里只在位置事务失败后被调用，原因固定 RELOCATE_FAILED。
func TestTalismanRefundsAdapter(t *testing.T) {
	ch := &fakeChannelled{}
	a := talismanRefunds{accounts: fakeAccountOf{acct: 77}, refunder: ch}
	res, err := a.RefundTalisman(context.Background(), 9, "tl1")
	if err != nil || res.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS || len(ch.got) != 1 ||
		ch.got[0] != (refundArgs{9, 77, "tl1", pb.RefundReason_REFUND_REASON_RELOCATE_FAILED}) {
		t.Fatalf("refund %v %v calls %+v", res, err, ch.got)
	}

	var pe *port.Error
	if _, err := (talismanRefunds{accounts: fakeAccountOf{err: errors.New("db down")}, refunder: ch}).
		RefundTalisman(context.Background(), 9, "tl1"); err == nil || errors.As(err, &pe) {
		t.Fatalf("account lookup failure %v: want a plain (unknown) error", err)
	}
	bad := &fakeChannelled{err: errors.New("malformed")}
	if _, err := (talismanRefunds{accounts: fakeAccountOf{acct: 77}, refunder: bad}).
		RefundTalisman(context.Background(), 9, ""); !errors.As(err, &pe) {
		t.Fatalf("malformed refund %v: want a *port.Error", err)
	}
}
