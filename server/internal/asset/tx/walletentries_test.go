package tx

import (
	"context"
	"testing"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// P2-C12b: a success's ledger rows reach the client in
// views.wallet_entries, one per row in ledger order, never merged; the
// stored result carries them, so a resend and a query replay them (the
// client dedups by entry_id). A refusal carries none.
func TestWalletEntriesInResultAndReplay(t *testing.T) {
	f := newFx(t)
	ctx := context.Background()
	entries := []*pb.WalletEntryView{
		{EntryId: 11, CurrencyId: "spirit_stone", Amount: 5, Reason: pb.WalletEntryReason_WALLET_ENTRY_REASON_SHOP_SELL},
		{EntryId: 12, CurrencyId: "spirit_stone", Amount: 5, Reason: pb.WalletEntryReason_WALLET_ENTRY_REASON_SHOP_SELL},
	}
	f.run = func(context.Context, *Work) (Outcome, error) {
		out := Success(&pb.AssetViewSync{RemovedItemIds: []string{"7"}})
		out.WalletEntries = entries
		return out, nil
	}
	r := f.e.Execute(ctx, moveCmd(charA, "w-1")).Result
	got := r.GetViews().GetWalletEntries()
	if len(got) != 2 || !proto.Equal(got[0], entries[0]) || !proto.Equal(got[1], entries[1]) {
		t.Fatalf("wallet_entries %v, want the two rows in order", got)
	}
	if q := f.e.Query(ctx, charKey("w-1")).GetResult(); len(q.GetViews().GetWalletEntries()) != 2 {
		t.Errorf("queried result %v lacks the wallet entries", q)
	}
	if again := f.e.Execute(ctx, moveCmd(charA, "w-1")); !again.Replayed || len(again.Result.GetViews().GetWalletEntries()) != 2 {
		t.Errorf("replayed result %v lacks the wallet entries", again.Result)
	}
	f.run = func(context.Context, *Work) (Outcome, error) {
		out := Reject(pb.ErrorCode_ERROR_CODE_BAG_FULL)
		out.WalletEntries = entries
		return out, nil
	}
	if r := f.e.Execute(ctx, moveCmd(charA, "w-2")).Result; len(r.GetViews().GetWalletEntries()) != 0 {
		t.Errorf("refusal carries wallet entries %v", r.GetViews().GetWalletEntries())
	}
}
