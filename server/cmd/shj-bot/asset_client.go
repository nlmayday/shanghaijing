package main

import (
	"sort"
	"strings"
	"time"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// The asset command client (P2-D11): pickup, NPC purchase and sale,
// equip, warehouse deposit and withdrawal, each with its own request_id,
// and the result query. Only intents go out (AGENTS.md §4): prices and
// versions are the ones the server showed. The latency from send to the
// first AssetCommandResult is measured per operation (NFR-LAT-001).

// classAsset is the latency class of asset commands; per operation the
// class is classAsset + "." + the operation name.
const classAsset = "asset"

// assetAnswerTimeout gives up on an unanswered asset command (a test tool
// value; the client contract is to query, never to resend blindly).
const assetAnswerTimeout = 15 * time.Second

// itemRef is an item a command moves: instance or stack ID, amount, and
// the version the bot saw.
type itemRef struct {
	id      string
	amount  int64
	version uint64
}

type assetSent struct {
	op pb.AssetOperation
	at time.Time
}

// assetTracker times the bot's asset commands until their first answer.
type assetTracker struct {
	sent map[string]assetSent
}

func newAssetTracker() *assetTracker { return &assetTracker{sent: map[string]assetSent{}} }

func (t *assetTracker) track(rid string, op pb.AssetOperation, at time.Time) {
	t.sent[rid] = assetSent{op: op, at: at}
}

func (t *assetTracker) pending() int { return len(t.sent) }

// opName is the operation's short lower-case name (shop_buy, pickup).
func opName(op pb.AssetOperation) string {
	return strings.ToLower(strings.TrimPrefix(op.String(), "ASSET_OPERATION_"))
}

// settle records the first answer of a tracked command: its latency, its
// result per operation and, unless it succeeded, its error code. Replayed
// answers and answers to untracked requests are not counted (false).
func (t *assetTracker) settle(r *pb.AssetCommandResult, envRid string, at time.Time, st *stats) bool {
	rid := r.GetRequestId()
	s, ok := t.sent[rid]
	if !ok {
		rid = envRid
		if s, ok = t.sent[rid]; !ok {
			return false
		}
	}
	delete(t.sent, rid)
	d := at.Sub(s.at)
	name := opName(s.op)
	st.latency(classAsset, d)
	st.latency(classAsset+"."+name, d)
	st.count("asset." + name + "." + strings.TrimPrefix(r.GetResult().String(), "ASSET_RESULT_"))
	if c := r.GetErrorCode(); c != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		st.count("asset_code." + codeName(c))
	}
	return true
}

// expire drops commands unanswered for longer than timeout and counts
// each as an error; it returns their request IDs, sorted.
func (t *assetTracker) expire(now time.Time, timeout time.Duration, st *stats) []string {
	var gone []string
	for rid, s := range t.sent {
		if now.Sub(s.at) > timeout {
			gone = append(gone, rid)
			delete(t.sent, rid)
			st.count("error.asset_unanswered")
		}
	}
	sort.Strings(gone)
	return gone
}

// ---- command bodies

func amounts(items []itemRef) ([]*pb.ItemAmount, []string, []*pb.ExpectedVersion) {
	var am []*pb.ItemAmount
	var ids []string
	var ev []*pb.ExpectedVersion
	for _, it := range items {
		am = append(am, &pb.ItemAmount{ItemId: it.id, Amount: it.amount})
		ids = append(ids, it.id)
		ev = append(ev, &pb.ExpectedVersion{TargetId: it.id, Version: it.version})
	}
	return am, ids, ev
}

// buyCommand buys qty of offer at the price the shop view showed.
func buyCommand(shopID string, o *pb.ShopOffer, qty int64, npc uint64) *pb.AssetCommand {
	return &pb.AssetCommand{Operation: pb.AssetOperation_ASSET_OPERATION_SHOP_BUY,
		Body: &pb.AssetCommand_ShopBuy{ShopBuy: &pb.ShopBuy{ShopId: shopID, OfferId: o.GetOfferId(), OfferVersion: o.GetOfferVersion(),
			Quantity: qty, ExpectedPrice: qty * o.GetUnitPrice(), CurrencyId: o.GetCurrencyId(), NpcEntityId: npc}}}
}

// sellCommand sells items for the sale preview's total, acknowledging the
// preview's evict count.
func sellCommand(items []itemRef, total int64, evictAck uint32, npc uint64) *pb.AssetCommand {
	am, ids, ev := amounts(items)
	return &pb.AssetCommand{Operation: pb.AssetOperation_ASSET_OPERATION_SHOP_SELL, TargetIds: ids, ExpectedVersions: ev,
		Body: &pb.AssetCommand_ShopSell{ShopSell: &pb.ShopSell{Items: am, ExpectedTotal: total, NpcEntityId: npc, AcknowledgedEvictCount: evictAck}}}
}

// equipCommand wears it in its own slot (as the bag's equip button does).
func equipCommand(it *pb.ItemInstanceView) *pb.AssetCommand {
	return &pb.AssetCommand{Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_EQUIP, TargetIds: []string{it.GetInstanceId()},
		ExpectedVersions: []*pb.ExpectedVersion{{TargetId: it.GetInstanceId(), Version: it.GetVersion()}},
		Body:             &pb.AssetCommand_ItemEquip{ItemEquip: &pb.ItemEquip{InstanceId: it.GetInstanceId(), EquipSlot: it.GetSlotId()}}}
}

func depositCommand(kind pb.ContainerKind, items []itemRef, npc uint64) *pb.AssetCommand {
	am, ids, ev := amounts(items)
	return &pb.AssetCommand{Operation: pb.AssetOperation_ASSET_OPERATION_WAREHOUSE_DEPOSIT, TargetIds: ids, ExpectedVersions: ev,
		Body: &pb.AssetCommand_WarehouseDeposit{WarehouseDeposit: &pb.WarehouseDeposit{Warehouse: kind, Items: am, NpcEntityId: npc}}}
}

func withdrawCommand(kind pb.ContainerKind, items []itemRef, npc uint64) *pb.AssetCommand {
	am, ids, ev := amounts(items)
	return &pb.AssetCommand{Operation: pb.AssetOperation_ASSET_OPERATION_WAREHOUSE_WITHDRAW, TargetIds: ids, ExpectedVersions: ev,
		Body: &pb.AssetCommand_WarehouseWithdraw{WarehouseWithdraw: &pb.WarehouseWithdraw{Warehouse: kind, Items: am, NpcEntityId: npc}}}
}

// wrapAsset stamps ac with its request_id, the handshake's config hash and
// the build, and wraps it in an envelope carrying the same request_id.
func wrapAsset(ac *pb.AssetCommand, rid, configHash, build string) *pb.Envelope {
	ac.RequestId, ac.ConfigHashSeen, ac.ClientBuild = rid, configHash, build
	return &pb.Envelope{RequestId: rid, Payload: &pb.Envelope_AssetCommand{AssetCommand: ac}}
}

func pickupEnvelope(rid string, drops ...string) *pb.Envelope {
	return &pb.Envelope{RequestId: rid, Payload: &pb.Envelope_PickupRequest{PickupRequest: &pb.PickupRequest{DropIds: drops}}}
}

// queryEnvelope asks for the result of request rid; the query itself has
// its own request_id.
func queryEnvelope(rid string) *pb.Envelope {
	return &pb.Envelope{RequestId: requestID(), Payload: &pb.Envelope_AssetResultQuery{AssetResultQuery: &pb.AssetResultQuery{RequestId: rid}}}
}

// ---- session side

// sendAsset sends ac under a new request_id and times it; it returns the
// envelope sent (a replay sends clones of it).
func (s *session) sendAsset(ac *pb.AssetCommand) *pb.Envelope {
	env := wrapAsset(ac, requestID(), s.configHash, s.cfg.build)
	s.assets.track(env.GetRequestId(), ac.GetOperation(), time.Now())
	s.lastAssetSeq = s.c.send(proto.Clone(env).(*pb.Envelope))
	return env
}

// sendPickup picks the drops up under a new request_id.
func (s *session) sendPickup(drops ...string) *pb.Envelope {
	env := pickupEnvelope(requestID(), drops...)
	s.assets.track(env.GetRequestId(), pb.AssetOperation_ASSET_OPERATION_PICKUP, time.Now())
	s.lastAssetSeq = s.c.send(proto.Clone(env).(*pb.Envelope))
	return env
}

// resend sends env again unchanged (same request_id): a replay.
func (s *session) resend(env *pb.Envelope) { s.c.send(proto.Clone(env).(*pb.Envelope)) }
