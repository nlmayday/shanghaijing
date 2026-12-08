package inventory

import (
	"context"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// Item categories (item_templates.category) the handlers check.
const (
	categoryConsumable = "CONSUMABLE"
	categoryQuest      = "QUEST_ITEM"
	ledgerUnlocked     = "UNLOCKED"
)

// lock and unlock change an instance's lock wherever the actor holds it
// (15 §6.2: a locked instance can still be worn and stored). Asking for
// the state it already has succeeds without a change.
func (h handlers) lock(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	return h.setLocked(ctx, w, w.Cmd.Body.GetItemLock().GetItemId(), w.Cmd.Body.GetItemLock() != nil, true)
}

func (h handlers) unlock(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	return h.setLocked(ctx, w, w.Cmd.Body.GetItemUnlock().GetItemId(), w.Cmd.Body.GetItemUnlock() != nil, false)
}

func (h handlers) setLocked(ctx context.Context, w *tx.Work, item string, present, locked bool) (tx.Outcome, error) {
	c := h.begin(w)
	id, ok := c.target(item)
	if !present || !ok {
		return invalid()
	}
	it, refused, err := c.lockOwned(ctx, id)
	if refused != nil || err != nil {
		return deref(refused), err
	}
	kinds := containerKinds(it)
	next, err := instance.SetLocked(ctx, c.st, c.op, id, versionOr(c.expected(), it), locked)
	if err != nil {
		return c.fail(ctx, err, kinds...)
	}
	if next.Version != it.Version {
		c.w.Emit(h.lockEvent(c, next))
	}
	return c.done(ctx, kinds...)
}

// Lock telemetry (ISS-265; 06_data/03 §2: deduplicated by event name,
// instance ID and state version).
const (
	EventLocked   = "asset.instance.locked"
	EventUnlocked = "asset.instance.unlocked"
)

// lockEvent is the BUSINESS event of a lock change; an unlock carries the
// absolute end of the unlock cooldown.
func (h handlers) lockEvent(c *cmdCtx, it instance.Item) telemetry.Event {
	ev := telemetry.Event{Name: EventLocked, Class: telemetry.ClassBusiness, OccurredUnixMs: c.w.Now.UnixMilli(),
		Character: c.w.Cmd.Actor, Account: c.w.Cmd.Account, RequestID: c.w.Cmd.RequestID, TestMarked: it.TestMarked(),
		RootEventID: c.w.RootEventID, Fields: []telemetry.Field{
			telemetry.String("instance_id", strconv.FormatInt(it.ID, 10)),
			telemetry.String("location", string(it.Place.Location)), telemetry.Int("quantity", it.Amount),
			telemetry.String("request_id", c.w.Cmd.RequestID), telemetry.Int("state_version", it.Version)}}
	if !it.Locked {
		ev.Name = EventUnlocked
		ev.Fields = append(ev.Fields, telemetry.Int("unlock_cooldown_until", c.w.Now.Add(h.d.UnlockCooldown).UnixMilli()))
	}
	return ev
}

// discard destroys one instance from the bag (15 §6.2), one per command:
// a stack in part (amount; 0 is the whole stack), equipment whole. Locked
// instances, instances within the unlock cooldown and quest items are
// refused; pending instances never reach here (the map loop's ASSET_PENDING).
func (h handlers) discard(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	b := w.Cmd.Body.GetItemDiscard()
	c := h.begin(w)
	id, ok := c.target(b.GetItemId())
	if b == nil || !ok || len(w.Cmd.TargetIDs) != 1 || b.GetAmount() < 0 {
		return invalid()
	}
	it, refused, err := c.lockOwned(ctx, id)
	if refused != nil || err != nil {
		return deref(refused), err
	}
	if out, stop, err := h.discardable(ctx, c, it); stop || err != nil {
		return out, err
	}
	amount := b.GetAmount()
	if amount == 0 || it.Kind != instance.KindStack {
		amount = it.Amount
	}
	if _, err := instance.Reduce(ctx, c.st, c.op, id, versionOr(c.expected(), it), amount, instance.LocDestroyed); err != nil {
		return c.fail(ctx, err, pb.ContainerKind_CONTAINER_KIND_BAG)
	}
	return c.done(ctx, pb.ContainerKind_CONTAINER_KIND_BAG)
}

// discardable refuses what may not be discarded: quest items and templates
// with droppable = false (BAG_ITEM_NOT_DISCARDABLE, 15 §5, ISS-264),
// anything outside the bag, locked instances and instances unlocked less
// than the cooldown ago (ASSET_UNLOCK_COOLDOWN). Equipment templates are
// not in item_templates; they are discardable until their table says
// otherwise.
func (h handlers) discardable(ctx context.Context, c *cmdCtx, it instance.Item) (tx.Outcome, bool, error) {
	switch {
	case h.quest(it) || (it.Kind == instance.KindStack && !h.d.Stacks.Droppable(it.TemplateID)):
		return tx.Reject(pb.ErrorCode_ERROR_CODE_BAG_ITEM_NOT_DISCARDABLE), true, nil
	case it.Place.ContainerKind != KindBag:
		return tx.Reject(pb.ErrorCode_ERROR_CODE_BAG_SLOT_INVALID), true, nil
	case it.Locked:
		return tx.Reject(pb.ErrorCode_ERROR_CODE_ASSET_ITEM_LOCKED), true, nil
	}
	at, found, err := c.st.LastEventAt(ctx, it.ID, ledgerUnlocked)
	if err != nil {
		return tx.Outcome{}, true, err
	}
	if found && c.w.Now.Sub(at) < h.d.UnlockCooldown {
		return tx.Reject(pb.ErrorCode_ERROR_CODE_ASSET_UNLOCK_COOLDOWN), true, nil
	}
	return tx.Outcome{}, false, nil
}

// quest reports a quest item: its template's category, or its place in
// the quest container.
func (h handlers) quest(it instance.Item) bool {
	cat, _ := h.d.Stacks.Category(it.TemplateID)
	return cat == categoryQuest || it.Place.ContainerKind == KindQuestBag
}

// use consumes amount (0 is 1) of a consumable stack in the bag; the
// stack ends CONSUMED when nothing is left. The effect is applied by the
// world after the commit (A line); this command only consumes.
func (h handlers) use(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	b := w.Cmd.Body.GetItemUse()
	c := h.begin(w)
	id, ok := c.target(b.GetItemId())
	if b == nil || !ok || b.GetAmount() < 0 {
		return invalid()
	}
	it, refused, err := c.lockOwned(ctx, id)
	if refused != nil || err != nil {
		return deref(refused), err
	}
	// Templates marked use_closed (items whose use is not open yet, such as
	// the help flare) are refused: nothing is consumed and no ledger row is
	// written. Channelled items like the return talisman are open: the world
	// submits ITEM_USE only when the channel completes (P2-A16).
	if cat, _ := h.d.Stacks.Category(it.TemplateID); cat != categoryConsumable || it.Place.ContainerKind != KindBag ||
		h.d.Stacks.UseClosed(it.TemplateID) {
		return reject(pb.ErrorCode_ERROR_CODE_BAG_ITEM_NOT_USABLE)
	}
	amount := max(b.GetAmount(), 1)
	if _, err := instance.Reduce(ctx, c.st, c.op, id, versionOr(c.expected(), it), amount, instance.LocConsumed); err != nil {
		return c.fail(ctx, err, pb.ContainerKind_CONTAINER_KIND_BAG)
	}
	return c.done(ctx, pb.ContainerKind_CONTAINER_KIND_BAG)
}
