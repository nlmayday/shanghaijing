package shop

import (
	"errors"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/buybackdb"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
)

// saleFacts are the equipment inputs a sale judges (equipment_instances).
type saleFacts = buybackdb.Facts

const questBagKind = "QUEST_BAG"

// starterSource is the source class of the temporary starter weapon
// (ISS-305①; instance.Create's STARTER).
const starterSource = "STARTER"

// sellBlock is why the NPC does not take piece it from character, in a
// batch or alone; UNSPECIFIED when it does (24 §7.1, §7.2; 15 §8):
//   - only the character's own bag: equipped pieces say EQUIPPED, quest
//     container items QUEST_ITEM, anything elsewhere NOT_BUYABLE;
//   - test-marked instances (GM, TEST, or marked as a test account's,
//     ISS-407) only from a test account (sellerTest; 总指挥 2026-12-31),
//     never from a regular one (AGENTS.md §4);
//   - locked pieces never (P2-B05);
//   - stacks never: materials are not bought for spirit stone, bought-bound
//     goods sell back for 0, souls go to their own systems (24 §7.2);
//   - sets and uniques have no NPC sale (24 §7.1);
//   - the temporary starter weapon (source STARTER) is never sold: it
//     cannot be traded, sold or salvaged (ISS-305①);
//   - in a batch, the high-value protection of batch salvage: the
//     configured grades and aptitude bands (宝品以上, 极品资质, 天然极限),
//     enhanced and reforged pieces must be sold alone (PROTECTED,
//     ISS-306②).
//
// Tutorial gear sells (for 0, econ.SaleProceeds). The pending mark and the
// unlock cooldown are judged elsewhere (the map loop; the handler).
func sellBlock(it instance.Item, f saleFacts, batch bool, character int64, sellerTest bool,
	rules bind.Buyback) pb.SellBlockReason {
	switch {
	case it.Place.Location == instance.LocEquipped:
		return pb.SellBlockReason_SELL_BLOCK_REASON_EQUIPPED
	case it.Place.ContainerKind == questBagKind:
		return pb.SellBlockReason_SELL_BLOCK_REASON_QUEST_ITEM
	case it.Place.Location != instance.LocBag || it.Place.OwnerChar != character:
		return pb.SellBlockReason_SELL_BLOCK_REASON_NOT_BUYABLE
	case it.TestMarked() && !sellerTest:
		return pb.SellBlockReason_SELL_BLOCK_REASON_TEST_MARKED
	case it.Locked:
		return pb.SellBlockReason_SELL_BLOCK_REASON_LOCKED
	case it.Kind != instance.KindEquipment || f.SetID != "" || f.UniqueID != "" || it.Source.Class == starterSource:
		return pb.SellBlockReason_SELL_BLOCK_REASON_NOT_BUYABLE
	case batch && (rules.BatchProtected(f.Quality, f.Band) || f.Enhance > 0 || f.Reforged):
		return pb.SellBlockReason_SELL_BLOCK_REASON_PROTECTED
	}
	return pb.SellBlockReason_SELL_BLOCK_REASON_UNSPECIFIED
}

// blockCode is the command's refusal for a block reason: locked pieces
// answer ASSET_ITEM_LOCKED as every bag command does, the batch protection
// SELL_PROTECTED (ISS-306②), the rest SHOP_NOT_SELLABLE.
func blockCode(r pb.SellBlockReason) pb.ErrorCode {
	switch r {
	case pb.SellBlockReason_SELL_BLOCK_REASON_LOCKED:
		return pb.ErrorCode_ERROR_CODE_ASSET_ITEM_LOCKED
	case pb.SellBlockReason_SELL_BLOCK_REASON_PROTECTED:
		return pb.ErrorCode_ERROR_CODE_SELL_PROTECTED
	}
	return pb.ErrorCode_ERROR_CODE_SHOP_NOT_SELLABLE
}

// saleLine is one judged piece of a sale or its preview.
type saleLine struct {
	it    instance.Item
	facts saleFacts
	price int64
	block pb.SellBlockReason
}

// judge judges every piece and prices the sellable ones; total is the sum
// of their proceeds. sellerTest: the character's account is a test account
// (read in the command's transaction, or the preview's read).
func judge(items []instance.Item, facts map[int64]saleFacts, character int64, sellerTest bool,
	rules bind.Buyback) ([]saleLine, int64, error) {
	batch := len(items) > 1
	lines := make([]saleLine, len(items))
	var total int64
	for i, it := range items {
		f := facts[it.ID]
		l := saleLine{it: it, facts: f, block: sellBlock(it, f, batch, character, sellerTest, rules)}
		if l.block == pb.SellBlockReason_SELL_BLOCK_REASON_UNSPECIFIED {
			p, err := econ.SaleProceeds(f.Liability, f.Entitlement)
			if err != nil {
				return nil, 0, err
			}
			l.price = p
			total += p
		}
		lines[i] = l
	}
	return lines, total, nil
}

// ErrTooManyPieces: a sale or its preview lists more pieces than one sale
// may hold, the buyback cap (ISS-306⑥); the client sells in batches.
var ErrTooManyPieces = errors.New("shop: more pieces than one sale may hold")

// sellBack is what a shop offer's goods sell back to an NPC for
// (ShopOffer.sell_back_allowed, sell_back_price; ISS-306⑦): stacks are
// never bought back (24 §7.2); equipment as the offer's buyback flag says,
// for 0 — goods bought in a shop are bound on purchase and accrue no vendor
// liability, so their proceeds (econ.SaleProceeds of no liability) are 0.
func sellBack(o bind.ShopOffer, stackable bool) (bool, int64) {
	if stackable || !o.BuybackEligible {
		return false, 0
	}
	return true, 0
}

// evictions is how many of the oldest live entries a sale of n pieces
// pushes out of a list of live entries capped at limit (DEC-2026-155).
func evictions(live, n, limit int) int { return max(0, live+n-limit) }
