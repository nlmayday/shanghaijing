package shop_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

type wantEntry struct {
	reason pb.WalletEntryReason
	dir    pb.WalletDirection
	amount int64
}

func wantEntries(t *testing.T, what string, res *pb.AssetCommandResult, want ...wantEntry) {
	t.Helper()
	got := res.GetViews().GetWalletEntries()
	if len(got) != len(want) {
		t.Fatalf("%s wallet_entries %v, want %d", what, got, len(want))
	}
	for i, w := range want {
		g := got[i]
		if g.GetReason() != w.reason || g.GetDirection() != w.dir || g.GetAmount() != w.amount || g.GetEntryId() <= 0 ||
			g.GetCurrencyId() != stone || g.GetRequestId() != res.GetRequestId() || g.GetCounterpartyRef() != "" {
			t.Errorf("%s wallet_entries[%d] = %v, want %+v", what, i, g, w)
		}
	}
}

// P2-C12b: every shop command lists its ledger rows in
// views.wallet_entries; a two-piece sale writes two rows and lists two,
// never merged; a resend replays them.
func TestShopWalletEntries(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 1000)
	gain, loss := pb.WalletDirection_WALLET_DIRECTION_GAIN, pb.WalletDirection_WALLET_DIRECTION_LOSS
	res := v.run(t, buy("b1", "svc_kl_shop", "o_kl_ref", 1, 2, 200))
	wantResult(t, res, success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	wantEntries(t, "purchase", res, wantEntry{pb.WalletEntryReason_WALLET_ENTRY_REASON_SHOP_BUY, loss, 200})
	res = v.run(t, undo("u1", "b1"))
	wantResult(t, res, success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	wantEntries(t, "undo", res, wantEntry{pb.WalletEntryReason_WALLET_ENTRY_REASON_SHOP_BUY_UNDO, gain, 200})

	v.equip(t, basePiece(5001, 0, 4))
	v.equip(t, basePiece(5002, 1, 3))
	res = v.run(t, sell("s1", 7, 5001, 5002))
	wantResult(t, res, success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	sale := pb.WalletEntryReason_WALLET_ENTRY_REASON_SHOP_SELL
	wantEntries(t, "sale", res, wantEntry{sale, gain, 4}, wantEntry{sale, gain, 3})
	es := res.GetViews().GetWalletEntries()
	if es[0].GetEntryId() == es[1].GetEntryId() || es[0].GetSourceClass() != pb.SourceClass_SOURCE_CLASS_VENDOR_SALE {
		t.Errorf("sale rows %v", es)
	}
	replay := v.run(t, sell("s1", 7, 5001, 5002))
	wantEntries(t, "replayed sale", replay, wantEntry{sale, gain, 4}, wantEntry{sale, gain, 3})

	e := v.entries(t)[0]
	res = v.run(t, buyback("bb1", entryID(e), e.price))
	wantResult(t, res, success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	wantEntries(t, "buyback", res, wantEntry{pb.WalletEntryReason_WALLET_ENTRY_REASON_SHOP_BUYBACK, loss, e.price})
}
