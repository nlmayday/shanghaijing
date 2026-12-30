package shop

import (
	"context"
	"fmt"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/assetview"
	"github.com/nlmayday/shanghaijing/server/internal/persist/buybackdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
)

// buybackList is the buyback list of the live entries, oldest first: count,
// limit (the configured cap), near_full (one more sale evicts) and every
// entry buyable until markBuyable judges the bag and wallet.
func buybackList(live []buybackdb.Entry, rules bind.Buyback) *pb.BuybackView {
	bv := &pb.BuybackView{Count: uint32(len(live)), Limit: uint32(rules.Cap),
		NearFull: evictions(len(live), 1, rules.Cap) > 0}
	for _, e := range live {
		bv.Entries = append(bv.Entries, &pb.BuybackEntry{BuybackEntryId: strconv.FormatInt(e.ID, 10),
			ItemId: strconv.FormatInt(e.Item, 10), Price: econ.BuybackPrice(e.Price), CurrencyId: e.Currency,
			SoldAtUnixMs: e.SoldAt.UnixMilli(), ExpiresAtUnixMs: e.ExpiresAt.UnixMilli(), Buyable: true})
	}
	return bv
}

// markBuyable judges each entry against the free bag slots and balances
// (BAG_FULL first, then WALLET_INSUFFICIENT, as the command checks them).
func markBuyable(bv *pb.BuybackView, free int, balances map[string]int64) {
	for _, e := range bv.GetEntries() {
		switch {
		case free == 0:
			e.Buyable, e.BlockErrorCode = false, pb.ErrorCode_ERROR_CODE_BAG_FULL
		case balances[e.GetCurrencyId()] < e.GetPrice():
			e.Buyable, e.BlockErrorCode = false, pb.ErrorCode_ERROR_CODE_WALLET_INSUFFICIENT
		}
	}
}

// viewRoom is the free bag slot count and the balances of a result view.
func viewRoom(v *pb.AssetViewSync) (int, map[string]int64) {
	free := 0
	for _, c := range v.GetContainers() {
		if c.GetKind() == pb.ContainerKind_CONTAINER_KIND_BAG {
			free = int(c.GetCapacity()) - len(c.GetSlots())
		}
	}
	balances := map[string]int64{}
	for _, w := range v.GetWallets() {
		balances[w.GetCurrencyId()] = w.GetBalance()
	}
	return free, balances
}

// buyback fills a shop view's buyback list and the escrowed instances.
func (v *Viewer) buyback(ctx context.Context, a actorState, out *pb.ShopView) error {
	live, err := buybackdb.LiveEntries(ctx, v.q, a.character, a.now, false)
	if err != nil {
		return err
	}
	out.Buyback = buybackList(live, v.d.Buyback())
	markBuyable(out.Buyback, len(freeSlots(a.capacity, a.items)), a.balances)
	ids := make([]int64, len(live))
	for i, e := range live {
		ids[i] = e.Item
	}
	items, err := assetview.ItemsByID(ctx, v.q, ids)
	if err != nil {
		return err
	}
	out.BuybackItems, out.BuybackStacks = items.GetItems(), items.GetStacks()
	return nil
}

// peek reads the listed items in request order and their equipment facts;
// an unknown or foreign item reads as an empty one (NOT_BUYABLE).
func (v *Viewer) peek(ctx context.Context, character, account int64, items []*pb.ItemAmount) ([]instance.Item,
	map[int64]saleFacts, error) {
	ids := make([]int64, len(items))
	for i, ia := range items {
		ids[i], _ = strconv.ParseInt(ia.GetItemId(), 10, 64)
	}
	got, err := itemdb.New(v.q).Peek(ctx, ids...)
	if err != nil {
		return nil, nil, err
	}
	facts, err := buybackdb.SaleFacts(ctx, v.q, ids)
	if err != nil {
		return nil, nil, err
	}
	known := make([]instance.Item, len(ids))
	for i, id := range ids {
		it, ok := got[id]
		if !ok || (it.Place.OwnerChar != character && it.Place.OwnerAccount != account) {
			it = instance.Item{ID: id}
		}
		known[i] = it
	}
	return known, facts, nil
}

// SellPreview prices the pieces the player ticked for sale (ShopSellPreviewRequest
// → ShopSellPreview, payload 1104): per line the unit price or why the NPC
// does not take it, the total ShopSell.expected_total must carry, and the
// buyback list's count, limit and how many of its oldest entries the sale
// would evict (DEC-2026-155; 24 §8.2 超出前必须提示). An unknown or
// foreign item is a NOT_BUYABLE line. More pieces than one sale may hold
// (the buyback cap, ISS-306⑥) is ErrTooManyPieces. It reads outside any
// transaction.
func (v *Viewer) SellPreview(ctx context.Context, character, account int64, items []*pb.ItemAmount) (*pb.ShopSellPreview, error) {
	rules := v.d.Buyback()
	if len(items) > rules.Cap {
		return nil, fmt.Errorf("%w: %d pieces, at most %d", ErrTooManyPieces, len(items), rules.Cap)
	}
	known, facts, err := v.peek(ctx, character, account, items)
	if err != nil {
		return nil, err
	}
	test, err := itemdb.New(v.q).OwnerIsTest(ctx, instance.Place{OwnerChar: character})
	if err != nil {
		return nil, fmt.Errorf("shop: sell preview test mark of %d: %w", character, err)
	}
	lines, total, err := judge(known, facts, character, test, rules)
	if err != nil {
		return nil, err
	}
	live, err := buybackdb.LiveEntries(ctx, v.q, character, v.clk.Now(), false)
	if err != nil {
		return nil, err
	}
	return previewOf(items, lines, total, len(live), rules, v.hash()), nil
}

// previewOf is the ShopSellPreview of judged lines against a buyback list
// of live entries: the viewer's answer, and the fresh preview a sale
// refused for an unconfirmed eviction carries (ISS-306③).
func previewOf(items []*pb.ItemAmount, lines []saleLine, total int64, live int, rules bind.Buyback,
	hash string) *pb.ShopSellPreview {
	out := &pb.ShopSellPreview{Total: total, CurrencyId: rules.Currency, Sellable: len(lines) > 0,
		BuybackCount: uint32(live), BuybackLimit: uint32(rules.Cap),
		EvictCount: uint32(evictions(live, len(lines), rules.Cap)), ConfigHash: hash}
	for i, l := range lines {
		amount := items[i].GetAmount()
		if amount == 0 {
			amount = 1
		}
		out.Lines = append(out.Lines, &pb.ShopSellLine{ItemId: items[i].GetItemId(), Amount: amount, UnitPrice: l.price,
			Subtotal: l.price, BlockReason: l.block})
		if l.block != pb.SellBlockReason_SELL_BLOCK_REASON_UNSPECIFIED {
			out.Sellable = false
		}
	}
	return out
}
