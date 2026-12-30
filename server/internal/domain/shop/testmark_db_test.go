package shop_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

func (v *env) markedItems(t *testing.T) (marked, all int64) {
	t.Helper()
	return v.count(t, `SELECT count(*) FROM items WHERE container_id = $1 AND test_marked`, bag),
		v.count(t, `SELECT count(*) FROM items WHERE container_id = $1`, bag)
}

// ISS-407① (总指挥 2026-12-31): a test account's purchase is test-marked
// by the asset kernel (instance.Create), and a second purchase merged into
// that stack keeps it marked; a regular account's purchase is not marked.
func TestTestAccountPurchaseIsMarked(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 1000)
	if _, err := v.f.Pool.Exec(t.Context(), `UPDATE accounts SET is_test = true WHERE account_id = $1`, acct); err != nil {
		t.Fatal(err)
	}
	wantResult(t, v.run(t, buy("b1", "svc_kl_shop", "o_kl_ref", 1, 1, 100)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	wantResult(t, v.run(t, buy("b2", "svc_kl_shop", "o_kl_ref", 1, 1, 100)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if marked, all := v.markedItems(t); all == 0 || marked != all {
		t.Errorf("test account's purchases: %d of %d marked", marked, all)
	}
}

func TestRegularPurchaseIsNotMarked(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 1000)
	wantResult(t, v.run(t, buy("b1", "svc_kl_shop", "o_kl_ref", 1, 1, 100)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if marked, all := v.markedItems(t); all == 0 || marked != 0 {
		t.Errorf("regular purchases: %d of %d marked", marked, all)
	}
}
