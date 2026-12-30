package inventory_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/inventory"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// ISS-285（总指挥 2026-12-10）：测试标记以账号或角色为准，审计写入时按账号经 IsTestAccount 查。
// 测试账号退还背包满的 asset.refund.failed 带测试标记，即使退还的是自然来源（NATURAL）的符；
// 正式账号的自然来源符不带。
func TestRefundBagFullAuditCarriesTheAccountTestMark(t *testing.T) {
	for _, test := range []bool{true, false} {
		v := newEnvWith(t, inventory.BindTemplates(formalSnapshot(t)))
		v.exec(t, `UPDATE accounts SET is_test = $1 WHERE account_id = $2`, test, acct)
		v.talisman(t, 1001, 0, 1, "CHARACTER", "NATURAL", false)
		for i := int64(1); i < 10; i++ {
			v.stack(t, 1000+i+1, bag, "BAG", int(i), "mat_ref_lq", 1)
		}
		wantResult(t, v.run(t, use("rt1", 1001, 1)), ok, none)
		v.stack(t, 1100, bag, "BAG", 0, "mat_ref_lq", 1)
		wantResult(t, v.refund(t, char, "rt1"), reject, pb.ErrorCode_ERROR_CODE_BAG_FULL)
		evs, refused := v.events.named("asset.refund.failed")
		if len(evs) != 1 || len(refused) != 0 {
			t.Fatalf("test account %v: events %+v, refusals %v", test, evs, refused)
		}
		if evs[0].TestMarked != test {
			t.Errorf("test account %v: refund failure event test mark %v", test, evs[0].TestMarked)
		}
	}
}

// ISS-407⑤：退还的符保留原实例的测试标记（只加不去）：用掉的是带标记的自然来源符时，
// 不并入旁边不带标记的同类堆，新建的那一张带标记。正式账号同样如此（标记跟着实例走）。
func TestRefundKeepsTheInstanceTestMark(t *testing.T) {
	v := newEnvWith(t, inventory.BindTemplates(formalSnapshot(t)))
	v.talisman(t, 1001, 0, 1, "CHARACTER", "NATURAL", false)
	v.exec(t, `UPDATE items SET test_marked = true WHERE item_id = 1001`)
	v.talisman(t, 1002, 1, 5, "CHARACTER", "NATURAL", false)
	wantResult(t, v.run(t, use("rt1", 1001, 1)), ok, none)
	wantResult(t, v.refund(t, char, "rt1"), ok, none)
	if got := v.amount(t, 1002); got != 5 {
		t.Errorf("unmarked stack took the marked refund: amount %d", got)
	}
	if n := v.int(t, `SELECT count(*) FROM items WHERE template_id = $1 AND location = 'BAG' AND test_marked
		AND item_id NOT IN (1001, 1002) AND amount = 1`, talisman); n != 1 {
		t.Errorf("%d marked refunded pieces, want 1", n)
	}
}
