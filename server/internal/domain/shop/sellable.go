package shop

import (
	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/buybackdb"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
)

// saleFacts are the equipment inputs a sale judges (equipment_instances).
type saleFacts = buybackdb.Facts

const questBagKind = "QUEST_BAG"

// sellBlock is why the NPC does not take piece it from character, in a
// batch or alone; UNSPECIFIED when it does (24 §7.1, §7.2; 15 §8):
//   - only the character's own bag: equipped pieces say EQUIPPED, quest
//     container items QUEST_ITEM, anything elsewhere NOT_BUYABLE;
//   - test-marked instances (GM, TEST) never (AGENTS.md §4);
//   - locked pieces never (P2-B05);
//   - stacks never: materials are not bought for spirit stone, bought-bound
//     goods sell back for 0, souls go to their own systems (24 §7.2);
//   - sets and uniques have no NPC sale (24 §7.1);
//   - in a batch, the high-value protection of batch salvage: the
//     configured grades and aptitude bands (宝品以上, 极品资质, 天然极限),
//     enhanced and reforged pieces must be sold alone.
//
// Tutorial gear sells (for 0, econ.SaleProceeds). The pending mark and the
// unlock cooldown are judged elsewhere (the map loop; the handler).
func sellBlock(it instance.Item, f saleFacts, batch bool, character int64, rules bind.Buyback) pb.SellBlockReason {
	switch {
	case it.Place.Location == instance.LocEquipped:
		return pb.SellBlockReason_SELL_BLOCK_REASON_EQUIPPED
	case it.Place.ContainerKind == questBagKind:
		return pb.SellBlockReason_SELL_BLOCK_REASON_QUEST_ITEM
	case it.Place.Location != instance.LocBag || it.Place.OwnerChar != character:
		return pb.SellBlockReason_SELL_BLOCK_REASON_NOT_BUYABLE
	case it.TestMarked():
		return pb.SellBlockReason_SELL_BLOCK_REASON_TEST_MARKED
	case it.Locked:
		return pb.SellBlockReason_SELL_BLOCK_REASON_LOCKED
	case it.Kind != instance.KindEquipment || f.SetID != "" || f.UniqueID != "":
		return pb.SellBlockReason_SELL_BLOCK_REASON_NOT_BUYABLE
	case batch && (rules.BatchProtected(f.Quality, f.Band) || f.Enhance > 0 || f.Reforged):
		return pb.SellBlockReason_SELL_BLOCK_REASON_NOT_BUYABLE
	}
	return pb.SellBlockReason_SELL_BLOCK_REASON_UNSPECIFIED
}

// blockCode is the command's refusal for a block reason: locked pieces
// answer ASSET_ITEM_LOCKED as every bag command does, the rest
// SHOP_NOT_SELLABLE.
func blockCode(r pb.SellBlockReason) pb.ErrorCode {
	if r == pb.SellBlockReason_SELL_BLOCK_REASON_LOCKED {
		return pb.ErrorCode_ERROR_CODE_ASSET_ITEM_LOCKED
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
// of their proceeds.
func judge(items []instance.Item, facts map[int64]saleFacts, character int64, rules bind.Buyback) ([]saleLine, int64, error) {
	batch := len(items) > 1
	lines := make([]saleLine, len(items))
	var total int64
	for i, it := range items {
		f := facts[it.ID]
		l := saleLine{it: it, facts: f, block: sellBlock(it, f, batch, character, rules)}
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

// evictions is how many of the oldest live entries a sale of n pieces
// pushes out of a list of live entries capped at limit (DEC-2026-155).
func evictions(live, n, limit int) int { return max(0, live+n-limit) }
