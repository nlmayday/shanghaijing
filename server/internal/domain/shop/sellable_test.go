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
		{"stack", bagged(func(it *instance.Item) { it.Kind = instance.KindStack }), base, false,
			pb.SellBlockReason_SELL_BLOCK_REASON_NOT_BUYABLE},
		{"set", bagged(nil), with(func(f *saleFacts) { f.SetID = "s" }), false, pb.SellBlockReason_SELL_BLOCK_REASON_NOT_BUYABLE},
		{"unique", bagged(nil), with(func(f *saleFacts) { f.UniqueID = "u" }), false, pb.SellBlockReason_SELL_BLOCK_REASON_NOT_BUYABLE},
		{"bao alone", bagged(nil), with(func(f *saleFacts) { f.Quality = "bao" }), false, pb.SellBlockReason_SELL_BLOCK_REASON_UNSPECIFIED},
		{"bao in a batch", bagged(nil), with(func(f *saleFacts) { f.Quality = "bao" }), true, pb.SellBlockReason_SELL_BLOCK_REASON_NOT_BUYABLE},
		{"superb in a batch", bagged(nil), with(func(f *saleFacts) { f.Band = "superb" }), true, pb.SellBlockReason_SELL_BLOCK_REASON_NOT_BUYABLE},
		{"natural limit in a batch", bagged(nil), with(func(f *saleFacts) { f.Band = "natural_limit" }), true,
			pb.SellBlockReason_SELL_BLOCK_REASON_NOT_BUYABLE},
		{"enhanced in a batch", bagged(nil), with(func(f *saleFacts) { f.Enhance = 1 }), true, pb.SellBlockReason_SELL_BLOCK_REASON_NOT_BUYABLE},
		{"reforged in a batch", bagged(nil), with(func(f *saleFacts) { f.Reforged = true }), true, pb.SellBlockReason_SELL_BLOCK_REASON_NOT_BUYABLE},
		{"enhanced alone", bagged(nil), with(func(f *saleFacts) { f.Enhance = 1 }), false, pb.SellBlockReason_SELL_BLOCK_REASON_UNSPECIFIED},
	}
	for _, c := range cases {
		if got := sellBlock(c.it, c.f, c.batch, 11, rules); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}
