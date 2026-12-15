package shop_test

import (
	"testing"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// stoneLine is the currency line of a result (P2-B11b): the currencies
// row's display_name_key and currency_id, a positive amount.
func stoneLine(amount int64) *pb.RewardGrant {
	return &pb.RewardGrant{NameKey: stoneNameKey, RefId: stoneCode, Amount: amount}
}

func wantLines(t *testing.T, what string, got, want []*pb.RewardGrant) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s %v, want %v", what, got, want)
	}
	for i := range want {
		if !proto.Equal(got[i], want[i]) {
			t.Errorf("%s[%d] = %v, want %v", what, i, got[i], want[i])
		}
	}
}

// P2-B11b D/E: a purchase lists the goods in grants and the money in
// costs (chat “购买 … ×2，花费灵石 200”); its undo lists the refund in
// grants and the recalled goods in costs.
func TestPurchaseAndUndoCosts(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 1000)
	goods := &pb.RewardGrant{NameKey: "loc.item.mat_hs.name", RefId: "mat_hs", Amount: 2, Bound: true,
		IconAssetId: iconMatHS}
	res := v.run(t, buy("b1", "svc_kl_shop", "o_kl_ref", 1, 2, 200))
	wantResult(t, res, success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	wantLines(t, "purchase grants", res.GetGrants(), []*pb.RewardGrant{goods})
	wantLines(t, "purchase costs", res.GetCosts(), []*pb.RewardGrant{stoneLine(200)})
	res = v.run(t, undo("u1", "b1"))
	wantResult(t, res, success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	wantLines(t, "undo grants", res.GetGrants(), []*pb.RewardGrant{stoneLine(200)})
	wantLines(t, "undo costs", res.GetCosts(), []*pb.RewardGrant{goods})
	// A refusal takes nothing.
	res = v.run(t, buy("b2", "svc_kl_shop", "o_kl_ref", 1, 2, 999))
	wantResult(t, res, rejected, pb.ErrorCode_ERROR_CODE_SHOP_PRICE_CHANGED)
	if len(res.GetCosts()) != 0 || len(res.GetGrants()) != 0 {
		t.Errorf("refusal costs %v grants %v", res.GetCosts(), res.GetGrants())
	}
}

// The offer carries its template's configured icon_asset_id, not one
// derived from the template ID (every potion tier shares one).
func TestOfferIconAssetID(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 0)
	if got := offerIn(v.view(t, "svc_kl_shop"), "o_kl_ref").GetIconAssetId(); got != iconMatHS {
		t.Errorf("material offer icon %q, want %q", got, iconMatHS)
	}
	if got := offerIn(v.view(t, "svc_city_shop"), "o_city_hp3").GetIconAssetId(); got != iconPotion {
		t.Errorf("potion offer icon %q, want %q", got, iconPotion)
	}
}

// P2-B11b D: a buyback costs the buyback price; a sale costs nothing (its
// proceeds are not a grant line either: the chat reads the sale event).
func TestBuybackCosts(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 0)
	v.equip(t, basePiece(5001, 0, 4))
	res := v.run(t, sell("s1", 4, 5001))
	wantResult(t, res, success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if len(res.GetCosts()) != 0 {
		t.Errorf("sale costs %v", res.GetCosts())
	}
	res = v.run(t, buyback("b1", entryID(v.entries(t)[0]), 4))
	wantResult(t, res, success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	wantLines(t, "buyback costs", res.GetCosts(), []*pb.RewardGrant{stoneLine(4)})
}
