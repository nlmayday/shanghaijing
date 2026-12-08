package inventory_test

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/domain/inventory"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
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

// 服务端组装的退还命令：操作 ITEM_USE_REFUND、角色范围、派生的 request_id、载荷带原 request_id；
// 空的原 request_id 不组装。
func TestNewUseRefundCommand(t *testing.T) {
	cmd, err := inventory.NewUseRefundCommand(char, acct, "rt1", t0)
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
	case !ok || p.GetUseRequestId() != "rt1":
		t.Errorf("payload %v", cmd.Payload)
	}
	if _, err := inventory.NewUseRefundCommand(char, acct, "", t0); err == nil {
		t.Error("empty use request_id accepted")
	}
}
