package inventory

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

// Refund of a channelled position-transfer use (ISS-275①, 总指挥裁决
// 2026-12-09): the return talisman's ITEM_USE commits before the position
// transaction; when that transaction then fails, the world submits the
// server-built ITEM_USE_REFUND and the character gets one back.
const (
	// useKindReturnCamp is item_templates.use_kind of the consumables whose
	// use is a channel followed by a position transfer; only they refund.
	useKindReturnCamp = "RETURN_CAMP"
	// refundAmount is how many a refund gives back: one (ISS-275① ruling).
	refundAmount = 1
	// refundRoot is the generating root event kind of a refunded instance
	// (06_data/03 §2 COMPENSATION; instance.ValidRootEvent).
	refundRoot = "compensation:"
	// refundPrefix and refundHashHex make the derived request ID.
	refundPrefix  = "refund:"
	refundHashHex = 32
)

// RefundRequestID derives the refund's request ID from the use's:
// "refund:" followed by the first 32 hexadecimal digits of the SHA-256 of
// the use's request ID. It is 39 characters whatever the input (the result
// tables take 128), and the same use always gives the same ID, so one use
// refunds at most once and a repeated refund returns the stored result.
func RefundRequestID(useRequestID string) string {
	sum := sha256.Sum256([]byte(useRequestID))
	return refundPrefix + hex.EncodeToString(sum[:])[:refundHashHex]
}

// NewUseRefundCommand builds the server-only ITEM_USE_REFUND of a
// character's committed use, under the derived request ID.
func NewUseRefundCommand(character, account int64, useRequestID string, now time.Time) (tx.Command, error) {
	if useRequestID == "" {
		return tx.Command{}, fmt.Errorf("%w: refund without the use's request_id", tx.ErrInvalid)
	}
	return tx.NewServerCommand(tx.ScopeCharacter, character, account, pb.AssetOperation_ASSET_OPERATION_ITEM_USE_REFUND,
		RefundRequestID(useRequestID), &pb.ItemUseRefund{UseRequestId: useRequestID}, now)
}

// Executor runs asset commands (asset/tx.Executor).
type Executor interface {
	Execute(ctx context.Context, cmd tx.Command) tx.Reply
}

// Refunder submits refunds through the asset executor; the world calls it
// when a position transaction fails after its ITEM_USE committed.
type Refunder struct {
	exec  Executor
	clock clock.Clock
}

// NewRefunder checks the dependencies.
func NewRefunder(exec Executor, clk clock.Clock) (*Refunder, error) {
	if exec == nil || clk == nil {
		return nil, errors.New("inventory: NewRefunder needs an executor and a clock")
	}
	return &Refunder{exec: exec, clock: clk}, nil
}

// RefundChannelledUse refunds one of what the character's ITEM_USE
// useRequestID consumed and returns the asset result: SUCCESS with the bag
// view; REJECTED ASSET_NOT_FOUND when that use does not exist, did not
// succeed or is not the character's; BAG_ITEM_NOT_USABLE when the item is
// not a channelled position transfer (use_kind RETURN_CAMP); BAG_FULL when
// the bag has no free slot. A repeated call returns the stored result. The
// error is only a malformed request (empty useRequestID).
func (r *Refunder) RefundChannelledUse(ctx context.Context, character, account int64,
	useRequestID string) (*pb.AssetCommandResult, error) {
	cmd, err := NewUseRefundCommand(character, account, useRequestID, r.clock.Now())
	if err != nil {
		return nil, err
	}
	return r.exec.Execute(ctx, cmd).Result, nil
}

// refund is the ITEM_USE_REFUND handler: a new one-piece stack in the
// lowest free bag slot, keeping the consumed instance's template, binding,
// source (so its test mark) and expiry, rooted at compensation:<use's
// request ID>; the CREATED ledger row carries the derived request ID.
func (h handlers) refund(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	p, ok := w.Cmd.Payload.(*pb.ItemUseRefund)
	if !ok || p.GetUseRequestId() == "" || w.Cmd.RequestID != RefundRequestID(p.GetUseRequestId()) {
		return invalid()
	}
	c := h.begin(w)
	c.op.RootEventID = refundRoot + p.GetUseRequestId()
	orig, found, err := c.st.ConsumedBy(ctx, w.Cmd.Actor, p.GetUseRequestId())
	if err != nil {
		return tx.Outcome{}, fmt.Errorf("inventory: refund of %q: %w", p.GetUseRequestId(), err)
	}
	if !found {
		return reject(pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND)
	}
	if orig.Kind != instance.KindStack || h.d.Stacks.UseKind(orig.TemplateID) != useKindReturnCamp {
		return reject(pb.ErrorCode_ERROR_CODE_BAG_ITEM_NOT_USABLE)
	}
	bagID, slot, out, err := c.freeBagSlot(ctx)
	if out != nil || err != nil {
		return deref(out), err
	}
	it := instance.Item{ID: int64(w.IDs.Next()), Kind: instance.KindStack, TemplateID: orig.TemplateID,
		Amount: refundAmount, Binding: orig.Binding, BoundOwnerID: orig.BoundOwnerID, Source: orig.Source,
		RootEventID: c.op.RootEventID, ExpiresAt: orig.ExpiresAt,
		Place: instance.InSlot(instance.LocBag, bagID, KindBag, slot, w.Cmd.Actor)}
	if _, err := instance.Create(ctx, c.st, c.op, it, nil); err != nil {
		return c.fail(ctx, err, pb.ContainerKind_CONTAINER_KIND_BAG)
	}
	return c.done(ctx, pb.ContainerKind_CONTAINER_KIND_BAG)
}

// freeBagSlot finds the actor's bag and its lowest free slot; the
// character lock keeps it free until the commit. out is the refusal when
// there is no bag (ASSET_NOT_FOUND) or no free slot (BAG_FULL).
func (c *cmdCtx) freeBagSlot(ctx context.Context) (int64, int, *tx.Outcome, error) {
	bag, ok, err := c.st.ContainerOf(ctx, c.w.Cmd.Actor, c.w.Cmd.Account, KindBag)
	if err != nil {
		return 0, 0, nil, err
	}
	if !ok {
		out := tx.Reject(pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND)
		return 0, 0, &out, nil
	}
	items, err := c.st.ItemsIn(ctx, bag.ID)
	if err != nil {
		return 0, 0, nil, fmt.Errorf("inventory: bag %d: %w", bag.ID, err)
	}
	taken := make(map[int]bool, len(items))
	for _, it := range items {
		taken[it.Place.Slot] = true
	}
	for s := 0; s < bag.Capacity; s++ {
		if !taken[s] {
			return bag.ID, s, nil, nil
		}
	}
	out := tx.Reject(pb.ErrorCode_ERROR_CODE_BAG_FULL)
	return 0, 0, &out, nil
}
