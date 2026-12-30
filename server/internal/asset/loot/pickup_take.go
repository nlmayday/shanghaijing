package loot

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/assetview"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/lootdb"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// Containers a pickup lands in: quest items go to the quest bag (15 §5),
// everything else to the bag.
const (
	kindBag       = "BAG"
	kindQuestBag  = "QUEST_BAG"
	categoryQuest = "QUEST_ITEM"
)

// take moves the drop's instance into the actor's bag, closes the drop as
// PICKED, writes the first picker as the equipment's original owner
// (ISS-289) and queues the events.
func (h pickupHandler) take(ctx context.Context, w *tx.Work, d lootdb.Drop) (tx.Outcome, error) {
	st := itemdb.New(w.Tx)
	got, err := st.Lock(ctx, d.ItemID)
	if err != nil {
		return tx.Outcome{}, fmt.Errorf("loot: pickup item %d: %w", d.ItemID, err)
	}
	it := got[d.ItemID]
	if it.Place.Location != instance.LocGround || it.Place.RefID != d.DropID {
		return tx.Outcome{}, fmt.Errorf("%w: drop %d item %d at %+v", tx.ErrInvariant, d.DropID, it.ID, it.Place)
	}
	kind := h.containerKind(it)
	c, ok, err := st.ContainerOf(ctx, w.Cmd.Actor, w.Cmd.Account, kind)
	if err != nil {
		return tx.Outcome{}, err
	}
	if !ok {
		return tx.Reject(pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND), nil
	}
	op := &instance.Op{RequestID: w.Cmd.RequestID, RootEventID: w.RootEventID,
		BusinessType: tx.OperationName(w.Cmd.Operation), BusinessID: w.Cmd.RequestID, ConfigHash: w.ConfigHash,
		Character: w.Cmd.Actor, Account: w.Cmd.Account, Now: w.Now, IDs: w.IDs}
	dest, placed, err := h.place(ctx, st, op, it, c.Container)
	if err != nil {
		return tx.Outcome{}, err
	}
	if !placed && h.stashes(d, w) {
		return h.stash(ctx, w, op, it, d)
	}
	if !placed {
		return tx.Reject(pb.ErrorCode_ERROR_CODE_BAG_FULL), nil
	}
	if it.Kind == instance.KindEquipment {
		if err := lootdb.SetOriginalOwner(ctx, w.Tx, it.ID, w.Cmd.Actor); err != nil {
			return tx.Outcome{}, err
		}
	}
	if err := lootdb.Close(ctx, w.Tx, d.DropID, lootplan.StatePicked, w.Cmd.Actor, w.Cmd.RequestID, w.Now); err != nil {
		return tx.Outcome{}, err
	}
	views, err := assetview.Containers(ctx, w.Tx, w.Cmd.Actor, w.Cmd.Account, []pb.ContainerKind{protoKind(kind)})
	if err != nil {
		return tx.Outcome{}, fmt.Errorf("loot: pickup views: %w", err)
	}
	for _, ev := range op.Events() {
		w.Emit(ev)
	}
	w.Emit(pickedEvent(w, it, dest, kind))
	if err := h.runHooks(ctx, w, it); err != nil {
		return tx.Outcome{}, err
	}
	return tx.Success(views, &pb.RewardGrant{RefId: it.TemplateID, Amount: it.Amount,
		Bound: it.Binding != instance.Unbound, IconAssetId: h.stacks.Icon(it.TemplateID), NameKey: h.stacks.NameKey(it.TemplateID)}), nil
}

// stashes reports an owner-only drop claimed at or after its expiry (the
// tutorial weapon's auto-claim, ISS-331): with a full bag it goes to the
// owner's reward stash. Before its expiry the owner's pickup with a full
// bag is refused BAG_FULL like any other and the drop stays.
func (h pickupHandler) stashes(d lootdb.Drop, w *tx.Work) bool {
	return h.overflow != nil && d.OwnerOnly() && !w.Now.Before(d.ExpiresAt)
}

// stash hands the instance to the overflow (reward stash) and closes the
// drop as PICKED: the instance moved to a legal location (05_technology/02
// §5.1). Pickup hooks (collect objectives) do not run: nothing reached the
// bag.
func (h pickupHandler) stash(ctx context.Context, w *tx.Work, op *instance.Op, it instance.Item,
	d lootdb.Drop) (tx.Outcome, error) {
	views, err := h.overflow.StashDrop(ctx, w, op, it, d.Entitlement)
	if err != nil {
		return tx.Outcome{}, fmt.Errorf("loot: stash drop %d: %w", d.DropID, err)
	}
	if err := lootdb.Close(ctx, w.Tx, d.DropID, lootplan.StatePicked, w.Cmd.Actor, w.Cmd.RequestID, w.Now); err != nil {
		return tx.Outcome{}, err
	}
	got, err := itemdb.New(w.Tx).Lock(ctx, it.ID)
	if err != nil {
		return tx.Outcome{}, fmt.Errorf("loot: stashed item %d: %w", it.ID, err)
	}
	for _, ev := range op.Events() {
		w.Emit(ev)
	}
	w.Emit(pickedEvent(w, it, got[it.ID], string(instance.LocPendingClaim)))
	return tx.Success(views, &pb.RewardGrant{RefId: it.TemplateID, Amount: it.Amount,
		Bound: it.Binding != instance.Unbound, IconAssetId: h.stacks.Icon(it.TemplateID), NameKey: h.stacks.NameKey(it.TemplateID)}), nil
}

// runHooks hands the picked instance (template and amount as it lay on
// the ground) to every pickup hook and queues their events.
func (h pickupHandler) runHooks(ctx context.Context, w *tx.Work, it instance.Item) error {
	p := Picked{Character: w.Cmd.Actor, TemplateID: it.TemplateID, Amount: it.Amount, RootEventID: w.RootEventID,
		RequestID: w.Cmd.RequestID, At: w.Now}
	for _, k := range h.hooks {
		evs, err := k.OnPickup(ctx, w.Tx, p)
		if err != nil {
			return fmt.Errorf("loot: pickup hook of %d: %w", it.ID, err)
		}
		for _, ev := range evs {
			w.Emit(ev)
		}
	}
	return nil
}

func (h pickupHandler) containerKind(it instance.Item) string {
	if cat, ok := h.stacks.Category(it.TemplateID); ok && cat == categoryQuest {
		return kindQuestBag
	}
	return kindBag
}

func protoKind(kind string) pb.ContainerKind {
	if kind == kindQuestBag {
		return pb.ContainerKind_CONTAINER_KIND_QUEST_BAG
	}
	return pb.ContainerKind_CONTAINER_KIND_BAG
}

// place puts the instance into container c: a stack merges into the first
// stack that takes all of it (instance.Merge, ISS-293: the ground stack is
// consumed, no merged_in; production was counted at the settlement), else
// it moves into the lowest free slot. placed is false when neither fits
// (BAG_FULL); the instance then stays on the ground.
func (h pickupHandler) place(ctx context.Context, st *itemdb.Store, op *instance.Op, it instance.Item,
	c instance.Container) (instance.Item, bool, error) {
	items, err := st.ItemsIn(ctx, c.ID)
	if err != nil {
		return instance.Item{}, false, err
	}
	if limit, known := h.stacks.StackLimit(it.TemplateID); known && it.Kind == instance.KindStack {
		arriving, err := instance.MarkedFor(ctx, st, it, instance.InSlot(instance.LocBag, c.ID, c.Kind, 0, op.Character))
		if err != nil {
			return instance.Item{}, false, err
		}
		for _, x := range items {
			if x.Locked || x.Amount+it.Amount > limit || instance.CanStack(arriving, x) != nil {
				continue
			}
			_, dest, err := instance.Merge(ctx, st, op, it.ID, it.Version, x.ID, x.Version, it.Amount, limit)
			return dest, err == nil, mapPlaceErr(err)
		}
	}
	slot, free := lowestFreeSlot(c.Capacity, items)
	if !free {
		return instance.Item{}, false, nil
	}
	dest, err := instance.Move(ctx, st, op, it.ID, it.Version, instance.InSlot(instance.LocBag, c.ID, c.Kind, slot, op.Character))
	return dest, err == nil, mapPlaceErr(err)
}

// mapPlaceErr: a lost slot race (the character lock makes it unexpected)
// or any other primitive failure rolls the pickup back as an error.
func mapPlaceErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, instance.ErrUnknownLocation) {
		return fmt.Errorf("%w: %w", tx.ErrInvariant, err)
	}
	return fmt.Errorf("loot: pickup place: %w", err)
}

// lowestFreeSlot is the lowest slot below capacity no item occupies.
func lowestFreeSlot(capacity int, items []instance.Item) (int, bool) {
	taken := make(map[int]bool, len(items))
	for _, it := range items {
		taken[it.Place.Slot] = true
	}
	for s := range capacity {
		if !taken[s] {
			return s, true
		}
	}
	return 0, false
}

// ownerView is the picker's own container holding the picked instance
// (the owner summary of a retried pickup, 05_technology/02 §5.1).
func (h pickupHandler) ownerView(ctx context.Context, w *tx.Work, itemID int64) (*pb.AssetViewSync, error) {
	got, err := itemdb.New(w.Tx).Lock(ctx, itemID)
	if err != nil {
		return nil, fmt.Errorf("loot: owner view %d: %w", itemID, err)
	}
	kind := pb.ContainerKind_CONTAINER_KIND_BAG
	if got[itemID].Place.ContainerKind == kindQuestBag {
		kind = pb.ContainerKind_CONTAINER_KIND_QUEST_BAG
	}
	return assetview.Containers(ctx, w.Tx, w.Cmd.Actor, w.Cmd.Account, []pb.ContainerKind{kind})
}

// pickedEvent is loot.instance.picked: the picked instance, the picker,
// the destination container and the ownership version (the destination
// instance's version after the pickup; deduplication key).
func pickedEvent(w *tx.Work, it, dest instance.Item, kind string) telemetry.Event {
	return telemetry.Event{Name: EventPicked, Class: telemetry.ClassBusiness, Character: w.Cmd.Actor,
		Account: w.Cmd.Account, TestMarked: it.TestMarked(), Fields: []telemetry.Field{
			telemetry.String("instance_id", strconv.FormatInt(it.ID, 10)), telemetry.Int("picker", w.Cmd.Actor),
			telemetry.String("destination", kind), telemetry.Int("ownership_version", dest.Version),
			telemetry.String("into_instance_id", strconv.FormatInt(dest.ID, 10)),
		}}
}
