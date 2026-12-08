package npc

import pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"

// Need is the NPC an asset command names (npc_entity_id) and the service
// type that NPC must provide (P2-S04 前置检查表, “距离某类 NPC”). ok is false
// for commands that need no NPC. The messages are those of
// asset_commands.proto that carry npc_entity_id: selling to an NPC goes
// with buyback (the same NPCs offer 出售、回购, 24 §4), dialogue choices
// with the quest service.
func Need(ac *pb.AssetCommand) (npcEntity uint64, t ServiceType, ok bool) {
	switch b := ac.GetBody().(type) {
	case *pb.AssetCommand_WarehouseDeposit:
		return b.WarehouseDeposit.GetNpcEntityId(), Warehouse, true
	case *pb.AssetCommand_WarehouseWithdraw:
		return b.WarehouseWithdraw.GetNpcEntityId(), Warehouse, true
	case *pb.AssetCommand_ShopBuy:
		return b.ShopBuy.GetNpcEntityId(), Shop, true
	case *pb.AssetCommand_ShopBuyUndo:
		return b.ShopBuyUndo.GetNpcEntityId(), Shop, true
	case *pb.AssetCommand_ShopSell:
		return b.ShopSell.GetNpcEntityId(), Buyback, true
	case *pb.AssetCommand_ShopBuyback:
		return b.ShopBuyback.GetNpcEntityId(), Buyback, true
	case *pb.AssetCommand_Teleport:
		return b.Teleport.GetNpcEntityId(), Transport, true
	case *pb.AssetCommand_QuestAccept:
		return b.QuestAccept.GetNpcEntityId(), Quest, true
	case *pb.AssetCommand_QuestSubmit:
		return b.QuestSubmit.GetNpcEntityId(), Quest, true
	case *pb.AssetCommand_DialogueChoose:
		return b.DialogueChoose.GetNpcEntityId(), Quest, true
	}
	return 0, "", false
}
