package inventory_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/domain/inventory"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

// ISS-275① 退还的 request_id 派生：refund: + sha256(原 request_id) 的十六进制前 32 位。定长 39，
// 原 request_id 再长也不超过结果表的 128；同一输入同一结果，不同输入不同结果。
func TestRefundRequestID(t *testing.T) {
	sum := sha256.Sum256([]byte("rt1"))
	want := "refund:" + hex.EncodeToString(sum[:])[:32]
	if got := inventory.RefundRequestID("rt1"); got != want {
		t.Fatalf("RefundRequestID(rt1) = %q, want %q", got, want)
	}
	long := strings.Repeat("x", 128)
	if got := inventory.RefundRequestID(long); len(got) != 39 {
		t.Errorf("derived length %d, want 39", len(got))
	}
	a, b := inventory.RefundRequestID("rt1"), inventory.RefundRequestID("rt1")
	if a != b || a == inventory.RefundRequestID("rt2") {
		t.Error("derivation is not deterministic per input")
	}
}

// 服务端组装的退还命令：操作 ITEM_USE_REFUND、角色范围、派生的 request_id、载荷带原 request_id
// 与退还原因（ISS-275① 补充）；空的原 request_id、未指定或未知的原因不组装。
func TestNewUseRefundCommand(t *testing.T) {
	cmd, err := inventory.NewUseRefundCommand(char, acct, "rt1", pb.RefundReason_REFUND_REASON_DEATH, t0)
	if err != nil {
		t.Fatal(err)
	}
	p, ok := cmd.Payload.(*pb.ItemUseRefund)
	switch {
	case cmd.Operation != pb.AssetOperation_ASSET_OPERATION_ITEM_USE_REFUND, cmd.Scope != tx.ScopeCharacter,
		cmd.Actor != char, cmd.Account != acct, cmd.Body != nil:
		t.Errorf("command %+v", cmd)
	case cmd.RequestID != inventory.RefundRequestID("rt1"):
		t.Errorf("request_id %q", cmd.RequestID)
	case !ok || p.GetUseRequestId() != "rt1" || p.GetReason() != pb.RefundReason_REFUND_REASON_DEATH:
		t.Errorf("payload %v", cmd.Payload)
	}
	if _, err := inventory.NewUseRefundCommand(char, acct, "", pb.RefundReason_REFUND_REASON_DEATH, t0); err == nil {
		t.Error("empty use request_id accepted")
	}
	for _, r := range []pb.RefundReason{pb.RefundReason_REFUND_REASON_UNSPECIFIED, pb.RefundReason(99)} {
		if _, err := inventory.NewUseRefundCommand(char, acct, "rt1", r, t0); err == nil {
			t.Errorf("reason %v accepted", r)
		}
	}
}

// 幂等以 request_id 为准：同一次使用以不同原因退还，请求哈希相同（原因不进哈希），重放拿到第一次
// 的存储结果，不是 REQUEST_ID_REUSED；不同的使用哈希不同。
func TestUseRefundHashIgnoresReason(t *testing.T) {
	reasons := []pb.RefundReason{pb.RefundReason_REFUND_REASON_DEATH, pb.RefundReason_REFUND_REASON_LEFT_MAP,
		pb.RefundReason_REFUND_REASON_CAMP_UNAVAILABLE, pb.RefundReason_REFUND_REASON_RELOCATE_FAILED}
	first, err := inventory.NewUseRefundCommand(char, acct, "rt1", reasons[0], t0)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range reasons[1:] {
		c, err := inventory.NewUseRefundCommand(char, acct, "rt1", r, t0)
		if err != nil {
			t.Fatal(err)
		}
		if c.RequestHash != first.RequestHash {
			t.Errorf("reason %v changed the request hash", r)
		}
	}
	other, err := inventory.NewUseRefundCommand(char, acct, "rt2", reasons[0], t0)
	if err != nil {
		t.Fatal(err)
	}
	if other.RequestHash == first.RequestHash {
		t.Error("two uses share a request hash")
	}
}

type fakeExecutor struct{ got []tx.Command }

func (f *fakeExecutor) Execute(_ context.Context, cmd tx.Command) tx.Reply {
	f.got = append(f.got, cmd)
	return tx.Reply{Result: &pb.AssetCommandResult{Result: pb.AssetResult_ASSET_RESULT_SUCCESS}}
}

// Refunder 把原因带进退还命令；未指定原因是请求不合法（INVALID_ARGUMENT），不提交。
func TestRefunderPassesReason(t *testing.T) {
	ex := &fakeExecutor{}
	r, err := inventory.NewRefunder(ex, clock.NewFake(t0))
	if err != nil {
		t.Fatal(err)
	}
	res, err := r.RefundChannelledUse(context.Background(), char, acct, "rt1", pb.RefundReason_REFUND_REASON_LEFT_MAP)
	if err != nil || res.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS || len(ex.got) != 1 {
		t.Fatalf("refund %v %v, %d submitted", res, err, len(ex.got))
	}
	if p, _ := ex.got[0].Payload.(*pb.ItemUseRefund); p.GetReason() != pb.RefundReason_REFUND_REASON_LEFT_MAP {
		t.Errorf("payload %v", ex.got[0].Payload)
	}
	if _, err := r.RefundChannelledUse(context.Background(), char, acct, "rt1",
		pb.RefundReason_REFUND_REASON_UNSPECIFIED); !errors.Is(err, tx.ErrInvalid) {
		t.Errorf("unspecified reason: %v, want tx.ErrInvalid", err)
	}
	if len(ex.got) != 1 {
		t.Errorf("an unspecified reason was submitted")
	}
}

// RefundReasonName：账本 reason 列写的短名（去掉 REFUND_REASON_ 前缀）。
func TestRefundReasonName(t *testing.T) {
	for r, want := range map[pb.RefundReason]string{
		pb.RefundReason_REFUND_REASON_DEATH: "DEATH", pb.RefundReason_REFUND_REASON_LEFT_MAP: "LEFT_MAP",
		pb.RefundReason_REFUND_REASON_CAMP_UNAVAILABLE: "CAMP_UNAVAILABLE",
		pb.RefundReason_REFUND_REASON_RELOCATE_FAILED:  "RELOCATE_FAILED",
	} {
		if got, ok := inventory.RefundReasonName(r); !ok || got != want {
			t.Errorf("RefundReasonName(%v) = %q %v, want %q", r, got, ok, want)
		}
	}
	for _, r := range []pb.RefundReason{pb.RefundReason_REFUND_REASON_UNSPECIFIED, pb.RefundReason(99)} {
		if _, ok := inventory.RefundReasonName(r); ok {
			t.Errorf("reason %v named", r)
		}
	}
}
