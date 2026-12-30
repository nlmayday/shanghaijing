package shop

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// formalBuyback binds the formal buyback rules.
func formalBuyback(t *testing.T) bind.Buyback {
	t.Helper()
	b, err := bind.BindBuyback(formalSnapshot(t))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The formal rules: 30 entries for 24 hours (24 §8.2), evicting the oldest
// (DEC-2026-155), paid in spirit stone.
func TestFormalBuybackBinds(t *testing.T) {
	b := formalBuyback(t)
	if b.Cap != 30 || b.TTL.Hours() != 24 || b.Currency != "spirit_stone" {
		t.Errorf("rules %+v", b)
	}
}

// What the NPC takes (24 §7.1, §7.2; 15 §8; AGENTS.md §4), alone and in a
// batch, and why not.
func TestSellBlock(t *testing.T) {
	rules := formalBuyback(t)
	bagged := func(mod func(*instance.Item)) instance.Item {
		it := instance.Item{ID: 1, Kind: instance.KindEquipment, Source: instance.Source{Class: "NATURAL"},
			Place: instance.InSlot(instance.LocBag, 9, "BAG", 0, 11)}
		if mod != nil {
			mod(&it)
		}
		return it
	}
	base := saleFacts{Quality: "ling", Band: "normal", Liability: 2}
	with := func(mod func(*saleFacts)) saleFacts {
		f := base
		mod(&f)
		return f
	}
	cases := []struct {
		name  string
		it    instance.Item
		f     saleFacts
		batch bool
		want  pb.SellBlockReason
	}{
		{"base piece", bagged(nil), base, false, pb.SellBlockReason_SELL_BLOCK_REASON_UNSPECIFIED},
		{"base piece in a batch", bagged(nil), base, true, pb.SellBlockReason_SELL_BLOCK_REASON_UNSPECIFIED},
		{"tutorial gear", bagged(nil), with(func(f *saleFacts) { f.Entitlement = true }), true, pb.SellBlockReason_SELL_BLOCK_REASON_UNSPECIFIED},
		{"equipped", bagged(func(it *instance.Item) { it.Place = instance.Equipped(8, "weapon", 11) }), base, false,
			pb.SellBlockReason_SELL_BLOCK_REASON_EQUIPPED},
		{"quest bag", bagged(func(it *instance.Item) { it.Place.ContainerKind = "QUEST_BAG" }), base, false,
			pb.SellBlockReason_SELL_BLOCK_REASON_QUEST_ITEM},
		{"warehouse", bagged(func(it *instance.Item) {
			it.Place = instance.InSlot(instance.LocCharWarehouse, 7, "CHAR_WAREHOUSE", 0, 11)
		}), base, false, pb.SellBlockReason_SELL_BLOCK_REASON_NOT_BUYABLE},
		{"test marked", bagged(func(it *instance.Item) { it.Source.Class = "TEST" }), base, false,
			pb.SellBlockReason_SELL_BLOCK_REASON_TEST_MARKED},
		{"locked", bagged(func(it *instance.Item) { it.Locked = true }), base, false, pb.SellBlockReason_SELL_BLOCK_REASON_LOCKED},
		// ISS-407 (总指挥 2026-12-31): a test-marked natural piece (a test
		// account's drop) is refused from a regular account too.
		{"natural piece with the test mark", bagged(func(it *instance.Item) { it.TestMark = true }), base, false,
			pb.SellBlockReason_SELL_BLOCK_REASON_TEST_MARKED},
		{"stack", bagged(func(it *instance.Item) { it.Kind = instance.KindStack }), base, false,
			pb.SellBlockReason_SELL_BLOCK_REASON_NOT_BUYABLE},
		{"set", bagged(nil), with(func(f *saleFacts) { f.SetID = "s" }), false, pb.SellBlockReason_SELL_BLOCK_REASON_NOT_BUYABLE},
		{"unique", bagged(nil), with(func(f *saleFacts) { f.UniqueID = "u" }), false, pb.SellBlockReason_SELL_BLOCK_REASON_NOT_BUYABLE},
		{"bao alone", bagged(nil), with(func(f *saleFacts) { f.Quality = "bao" }), false, pb.SellBlockReason_SELL_BLOCK_REASON_UNSPECIFIED},
		// ISS-306②: the batch protection is its own reason (SELL_PROTECTED).
		{"bao in a batch", bagged(nil), with(func(f *saleFacts) { f.Quality = "bao" }), true, pb.SellBlockReason_SELL_BLOCK_REASON_PROTECTED},
		{"superb in a batch", bagged(nil), with(func(f *saleFacts) { f.Band = "superb" }), true, pb.SellBlockReason_SELL_BLOCK_REASON_PROTECTED},
		{"natural limit in a batch", bagged(nil), with(func(f *saleFacts) { f.Band = "natural_limit" }), true,
			pb.SellBlockReason_SELL_BLOCK_REASON_PROTECTED},
		{"enhanced in a batch", bagged(nil), with(func(f *saleFacts) { f.Enhance = 1 }), true, pb.SellBlockReason_SELL_BLOCK_REASON_PROTECTED},
		{"reforged in a batch", bagged(nil), with(func(f *saleFacts) { f.Reforged = true }), true, pb.SellBlockReason_SELL_BLOCK_REASON_PROTECTED},
		{"enhanced alone", bagged(nil), with(func(f *saleFacts) { f.Enhance = 1 }), false, pb.SellBlockReason_SELL_BLOCK_REASON_UNSPECIFIED},
		// ISS-305①: the starter weapon is never sold, alone or in a batch.
		{"starter weapon", bagged(func(it *instance.Item) { it.Source.Class = "STARTER" }),
			with(func(f *saleFacts) { f.Entitlement = true }), false, pb.SellBlockReason_SELL_BLOCK_REASON_NOT_BUYABLE},
		{"starter weapon in a batch", bagged(func(it *instance.Item) { it.Source.Class = "STARTER" }),
			with(func(f *saleFacts) { f.Entitlement = true }), true, pb.SellBlockReason_SELL_BLOCK_REASON_NOT_BUYABLE},
	}
	for _, c := range cases {
		if got := sellBlock(c.it, c.f, c.batch, 11, false, rules); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

// ISS-407 (总指挥 2026-12-31): a test account sells its test-marked pieces
// (GM, TEST or test-marked natural ones); the other rules still apply.
func TestSellBlockForTestAccount(t *testing.T) {
	rules := formalBuyback(t)
	base := saleFacts{Quality: "ling", Band: "normal", Liability: 2}
	piece := func(mod func(*instance.Item)) instance.Item {
		it := instance.Item{ID: 1, Kind: instance.KindEquipment, Source: instance.Source{Class: "NATURAL"},
			Place: instance.InSlot(instance.LocBag, 9, "BAG", 0, 11)}
		mod(&it)
		return it
	}
	cases := []struct {
		name string
		it   instance.Item
		want pb.SellBlockReason
	}{
		{"marked natural", piece(func(it *instance.Item) { it.TestMark = true }), pb.SellBlockReason_SELL_BLOCK_REASON_UNSPECIFIED},
		{"TEST source", piece(func(it *instance.Item) { it.Source.Class = "TEST" }), pb.SellBlockReason_SELL_BLOCK_REASON_UNSPECIFIED},
		{"GM source", piece(func(it *instance.Item) { it.Source.Class = "GM" }), pb.SellBlockReason_SELL_BLOCK_REASON_UNSPECIFIED},
		{"marked and locked", piece(func(it *instance.Item) { it.TestMark, it.Locked = true, true }),
			pb.SellBlockReason_SELL_BLOCK_REASON_LOCKED},
		{"marked stack", piece(func(it *instance.Item) { it.TestMark, it.Kind = true, instance.KindStack }),
			pb.SellBlockReason_SELL_BLOCK_REASON_NOT_BUYABLE},
	}
	for _, c := range cases {
		if got := sellBlock(c.it, base, false, 11, true, rules); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

// Each block reason's command refusal: locked pieces ASSET_ITEM_LOCKED, the
// batch protection SELL_PROTECTED (ISS-306②), the rest SHOP_NOT_SELLABLE.
func TestBlockCode(t *testing.T) {
	cases := map[pb.SellBlockReason]pb.ErrorCode{
		pb.SellBlockReason_SELL_BLOCK_REASON_LOCKED:      pb.ErrorCode_ERROR_CODE_ASSET_ITEM_LOCKED,
		pb.SellBlockReason_SELL_BLOCK_REASON_PROTECTED:   pb.ErrorCode_ERROR_CODE_SELL_PROTECTED,
		pb.SellBlockReason_SELL_BLOCK_REASON_NOT_BUYABLE: pb.ErrorCode_ERROR_CODE_SHOP_NOT_SELLABLE,
		pb.SellBlockReason_SELL_BLOCK_REASON_QUEST_ITEM:  pb.ErrorCode_ERROR_CODE_SHOP_NOT_SELLABLE,
	}
	for r, want := range cases {
		if got := blockCode(r); got != want {
			t.Errorf("%s: %s, want %s", r, got, want)
		}
	}
}

// ISS-306⑦: what a shop offer sells back for. Stacks are not bought back;
// equipment follows the offer's buyback flag and sells back for 0 (bought
// bound, no vendor liability accrued at purchase).
func TestSellBack(t *testing.T) {
	cases := []struct {
		name      string
		stackable bool
		eligible  bool
		allowed   bool
	}{
		{"stack", true, true, false},
		{"stack not eligible", true, false, false},
		{"equipment", false, true, true},
		{"equipment not eligible", false, false, false},
	}
	for _, c := range cases {
		ok, price := sellBack(bind.ShopOffer{BuybackEligible: c.eligible}, c.stackable)
		if ok != c.allowed || price != 0 {
			t.Errorf("%s: allowed %v price %d, want %v 0", c.name, ok, price, c.allowed)
		}
	}
}
