package shop_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// ISS-407 (总指挥 2026-12-31): only a test account may sell test-marked
// items to an NPC. A regular account selling a test-marked item (a test
// account's drop it picked up) is refused with the existing "the merchant
// does not take it" code; the preview judges by the same account.

func (v *env) markTest(t *testing.T, item int64) {
	t.Helper()
	if _, err := v.f.Pool.Exec(t.Context(), `UPDATE items SET test_marked = true WHERE item_id = $1`, item); err != nil {
		t.Fatal(err)
	}
}

func (v *env) makeTestAccount(t *testing.T) {
	t.Helper()
	if _, err := v.f.Pool.Exec(t.Context(), `UPDATE accounts SET is_test = true WHERE account_id = $1`, acct); err != nil {
		t.Fatal(err)
	}
}

// a. A test account sells its test-marked piece.
func TestTestAccountSellsTestMarkedPiece(t *testing.T) {
	t.Parallel()
	price := formalVendorPrice(t, "weapon", "ling", "lianqi")
	v := newEnv(t, 0)
	v.makeTestAccount(t)
	v.equip(t, basePiece(5401, 0, price))
	if n := v.count(t, `SELECT count(*) FROM items WHERE item_id = 5401 AND test_marked`); n != 1 {
		t.Fatal("a test account's piece is not test-marked")
	}
	if p := v.preview(t, 5401); p.GetTotal() != price || !p.GetSellable() {
		t.Errorf("test account's preview %v, want sellable for %d", p, price)
	}
	wantResult(t, v.run(t, sell("s1", price, 5401)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if got := v.balance(t); got != price {
		t.Errorf("balance %d, want %d", got, price)
	}
	if loc, _ := v.itemAt(t, 5401); loc != "NPC_BUYBACK_ESCROW" {
		t.Errorf("piece at %s, want the buyback escrow", loc)
	}
}

// b. A regular account selling a test-marked piece is refused; the piece
// and the wallet stay as they were.
func TestRegularAccountCannotSellTestMarkedPiece(t *testing.T) {
	t.Parallel()
	price := formalVendorPrice(t, "weapon", "ling", "lianqi")
	v := newEnv(t, 0)
	v.equip(t, basePiece(5402, 0, price))
	v.markTest(t, 5402)
	p := v.preview(t, 5402)
	if p.GetTotal() != 0 || len(p.GetLines()) != 1 ||
		p.GetLines()[0].GetBlockReason() != pb.SellBlockReason_SELL_BLOCK_REASON_TEST_MARKED {
		t.Errorf("regular account's preview %v, want the line blocked TEST_MARKED", p)
	}
	events := v.itemEvents(t, 5402)
	wantResult(t, v.run(t, sell("s1", 0, 5402)), rejected, pb.ErrorCode_ERROR_CODE_SHOP_NOT_SELLABLE)
	if got := v.balance(t); got != 0 {
		t.Errorf("balance %d, want 0", got)
	}
	if loc, _ := v.itemAt(t, 5402); loc != "BAG" {
		t.Errorf("piece at %s, want the bag", loc)
	}
	if n := v.itemEvents(t, 5402); n != events {
		t.Errorf("ledger rows %d → %d", events, n)
	}
	if n := len(v.entries(t)); n != 0 {
		t.Errorf("%d buyback entries", n)
	}
}

// c. A regular account selling a regular piece is unchanged.
func TestRegularAccountSellsRegularPiece(t *testing.T) {
	t.Parallel()
	price := formalVendorPrice(t, "weapon", "ling", "lianqi")
	v := newEnv(t, 0)
	v.equip(t, basePiece(5403, 0, price))
	wantResult(t, v.run(t, sell("s1", price, 5403)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if got := v.balance(t); got != price {
		t.Errorf("balance %d, want %d", got, price)
	}
}
