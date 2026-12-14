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
