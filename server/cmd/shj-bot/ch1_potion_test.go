package main

import (
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// serverStoneID is how the server keys the spirit stone wallet: wallets
// rows, WalletView.currency_id and ShopOffer.currency_id all carry the
// eco/currencies row id (persist/assetview readWallets,
// gamedata/bind/shop.go offer currency, domain/reward stoneRow), not the
// row's currency_id column that npc/offers.currency names.
const serverStoneID = "spirit_stone"

// restockBot is the offline chapter bot with the real w01 potion shop
// bound, standing next to the shop NPC (entity 77), no potion in the bag.
func restockBot(t *testing.T) (*ch1Bot, *session) {
	t.Helper()
	dir := filepath.Join("..", "..", "..", "data")
	e, err := loadEnv(dir, "w01")
	if err != nil {
		t.Fatal(err)
	}
	d, err := loadCh1Data(dir, e.nv.m)
	if err != nil {
		t.Fatal(err)
	}
	if d.potion == nil {
		t.Fatal("w01 must bind a potion shop")
	}
	b, s := offlineCh1(t)
	b.d = d
	b.c.npcEntity[d.potion.npc] = 77
	return b, s
}

// The wallet view the server sends (keyed by the currencies row id) is the
// wallet restock reads: with 25 spirit stones and no potion the bot opens
// the shop instead of asking for the wallet again forever.
func TestRestockReadsTheServerWalletKey(t *testing.T) {
	b, s := restockBot(t)
	b.c.applyViews(&pb.AssetViewSync{Full: true, KindsIncluded: []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_WALLETS},
		Wallets: []*pb.WalletView{{CurrencyId: serverStoneID, Balance: 25}}})
	now := time.Unix(2001, 0)
	if !b.restock(now) {
		t.Fatal("no potion, 25 stones, next to the shop: restock must be busy")
	}
	out := sent(s)
	if len(out) != 1 || out[0].GetShopViewRequest().GetShopId() != b.d.potion.shopID {
		t.Fatalf("want a ShopViewRequest for %s, got %v", b.d.potion.shopID, out)
	}
}

// primedState holds a bag potion stack and 40 spirit stones from a full
// view of both kinds.
func primedState() *ch1State {
	c := newCh1State()
	c.applyViews(&pb.AssetViewSync{Full: true,
		KindsIncluded: []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_CONTAINERS, pb.AssetViewKind_ASSET_VIEW_KIND_WALLETS},
		Stacks:        []*pb.StackView{{StackId: "s1", TemplateId: "item_hp_potion_t1", Amount: 2, Location: pb.ItemLocation_ITEM_LOCATION_BAG}},
		Wallets:       []*pb.WalletView{{CurrencyId: serverStoneID, Balance: 40}}})
	return c
}

func cachedStones(t *testing.T, c *ch1State) int64 {
	t.Helper()
	w, ok := c.wallet(serverStoneID)
	if !ok {
		t.Fatal("the wallet was dropped from the cache")
	}
	return w
}

// full = true replaces only the kinds it lists: a wallets-only full view
// keeps the bag, a containers-only one keeps the wallet, and a listed
// kind is replaced whole.
func TestFullViewReplacesOnlyListedKinds(t *testing.T) {
	c := primedState()
	c.applyViews(&pb.AssetViewSync{Full: true, KindsIncluded: []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_WALLETS},
		Wallets: []*pb.WalletView{{CurrencyId: serverStoneID, Balance: 55}}})
	if _, n := c.potionStack(map[string]int{"item_hp_potion_t1": 1}); n != 2 || cachedStones(t, c) != 55 {
		t.Fatalf("wallets-only full view: potions %d stones %d", n, cachedStones(t, c))
	}
	c.applyViews(&pb.AssetViewSync{Full: true, KindsIncluded: []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_CONTAINERS}})
	if _, n := c.potionStack(map[string]int{"item_hp_potion_t1": 1}); n != 0 || cachedStones(t, c) != 55 {
		t.Fatalf("containers-only full view: potions %d stones %d", n, cachedStones(t, c))
	}
	c.wallets["other"] = &pb.WalletView{CurrencyId: "other", Balance: 1}
	c.applyViews(&pb.AssetViewSync{Full: true, KindsIncluded: []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_WALLETS},
		Wallets: []*pb.WalletView{{CurrencyId: serverStoneID, Balance: 60}}})
	if _, ok := c.wallets["other"]; ok {
		t.Fatal("a full wallets view replaces the whole wallet table")
	}
}

// full = false overwrites by ID and leaves everything it does not carry:
// no wallets, or only wallet_entries, keeps the balance.
func TestDeltaViewKeepsWhatItDoesNotCarry(t *testing.T) {
	c := primedState()
	c.applyViews(&pb.AssetViewSync{})
	c.applyViews(&pb.AssetViewSync{WalletEntries: []*pb.WalletEntryView{{EntryId: 1, CurrencyId: serverStoneID,
		Direction: pb.WalletDirection_WALLET_DIRECTION_GAIN, Amount: 5, BalanceAfter: 45}}})
	if _, n := c.potionStack(map[string]int{"item_hp_potion_t1": 1}); n != 2 || cachedStones(t, c) != 40 {
		t.Fatalf("delta without views: potions %d stones %d (entries never change the balance)", n, cachedStones(t, c))
	}
	c.applyViews(&pb.AssetViewSync{Wallets: []*pb.WalletView{{CurrencyId: serverStoneID, Balance: 45}}})
	if cachedStones(t, c) != 45 {
		t.Fatalf("delta wallet overwrites by ID: %d", cachedStones(t, c))
	}
}

// A full view with no kinds_included breaks the server's promise: the
// cache stays as it was and a warning is queued for the log.
func TestFullViewWithoutKindsChangesNothing(t *testing.T) {
	c := primedState()
	c.applyViews(&pb.AssetViewSync{Full: true})
	if _, n := c.potionStack(map[string]int{"item_hp_potion_t1": 1}); n != 2 || cachedStones(t, c) != 40 {
		t.Fatalf("empty full view cleared the cache: potions %d stones %d", n, cachedStones(t, c))
	}
	b, _ := offlineCh1(t)
	var logs strings.Builder
	b.log = slog.New(slog.NewTextHandler(&logs, nil))
	b.c.applyViews(&pb.AssetViewSync{Full: true})
	b.think(time.Unix(2001, 0))
	if !strings.Contains(logs.String(), "level=WARN") || !strings.Contains(logs.String(), "kinds_included") {
		t.Fatalf("want a warning about the empty kinds_included:\n%s", logs.String())
	}
}

// Every reason restock does not go shopping is logged once when it starts
// and then at most once per shopNoteGap, and the report names it.
func TestRestockLogsEveryReasonPaced(t *testing.T) {
	cases := []struct {
		name, want string
		setup      func(b *ch1Bot)
	}{
		{"no shop", "没有卖回血药的药铺", func(b *ch1Bot) { b.d.potion = nil }},
		{"wallet unknown", "钱包未知", func(b *ch1Bot) {}},
		{"too poor", "灵石不够", func(b *ch1Bot) {
			b.c.applyViews(&pb.AssetViewSync{Wallets: []*pb.WalletView{{CurrencyId: serverStoneID, Balance: 3}}})
		}},
		{"in combat", "战斗中", func(b *ch1Bot) {
			b.c.applyViews(&pb.AssetViewSync{Wallets: []*pb.WalletView{{CurrencyId: serverStoneID, Balance: 30}}})
			b.c.inCombat, b.c.leavesAt = true, 0
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b, _ := restockBot(t)
			var logs strings.Builder
			b.log = slog.New(slog.NewTextHandler(&logs, nil))
			tc.setup(b)
			now := time.Unix(2001, 0)
			for i := range 30 { // 30 think steps within a few seconds: one log line
				if b.restock(now.Add(time.Duration(i) * thinkEvery)) {
					t.Fatal("restock must not be busy")
				}
			}
			if n := strings.Count(logs.String(), "暂不买药"); n != 1 || !strings.Contains(logs.String(), tc.want) {
				t.Fatalf("want one paced %q log, got %d:\n%s", tc.want, n, logs.String())
			}
			b.restock(now.Add(shopNoteGap + time.Hour))
			if n := strings.Count(logs.String(), "暂不买药"); n != 2 {
				t.Fatalf("after the gap the reason is logged again, got %d lines", n)
			}
			if md := b.rec.restMarkdown(true, time.Minute); !strings.Contains(md, "最后一次没去买的原因") || !strings.Contains(md, tc.want) {
				t.Fatalf("report lacks the reason:\n%s", md)
			}
		})
	}
}

// A confirmed purchase counts once with its bottles and stones; a refused
// one is counted and logged.
func TestPotionReplyCountsPurchases(t *testing.T) {
	b, _ := offlineCh1(t)
	var logs strings.Builder
	b.log = slog.New(slog.NewTextHandler(&logs, nil))
	now := time.Unix(2001, 0)
	buy := menuCmd{op: pb.AssetOperation_ASSET_OPERATION_SHOP_BUY, qty: 3, cost: 30}
	b.potionReply(buy, true, now)
	b.potionReply(buy, false, now)
	s := b.rec.rest
	if s.Purchases != 1 || s.PotionsBought != 3 || s.StonesSpent != 30 || s.BuysRefused != 1 {
		t.Fatalf("stats %+v", s)
	}
	if !strings.Contains(logs.String(), "买药成功") || !strings.Contains(logs.String(), "买药被拒") {
		t.Fatalf("logs:\n%s", logs.String())
	}
	if md := b.rec.restMarkdown(true, time.Minute); !strings.Contains(md, "买药 1 次共 3 瓶，花灵石 30，买药被拒 1 次") {
		t.Fatalf("report:\n%s", md)
	}
}
