package inventory

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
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
	// refundReasonPrefix is stripped from RefundReason names for the ledger.
	refundReasonPrefix = "REFUND_REASON_"
	// refundSource is the merged_in source_type of a refund (ISS-278).
	refundSource = "COMPENSATION"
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

// RefundReasonName is the short name of a refund reason written to the
// ledger's reason column (DEATH, LEFT_MAP, CAMP_UNAVAILABLE,
// RELOCATE_FAILED); false for UNSPECIFIED and unknown values.
func RefundReasonName(r pb.RefundReason) (string, bool) {
	if r == pb.RefundReason_REFUND_REASON_UNSPECIFIED {
		return "", false
	}
	if _, known := pb.RefundReason_name[int32(r)]; !known {
		return "", false
	}
	return strings.TrimPrefix(r.String(), refundReasonPrefix), true
}

// NewUseRefundCommand builds the server-only ITEM_USE_REFUND of a
// character's committed use, under the derived request ID, carrying the
// reason (ISS-275① 补充). Idempotency is by request ID alone: the request
// hash covers only the use's request ID, not the reason, so a resend of
// the same use with another reason returns the stored result of the first
// (and the ledger keeps the first reason) instead of REQUEST_ID_REUSED.
func NewUseRefundCommand(character, account int64, useRequestID string, reason pb.RefundReason,
	now time.Time) (tx.Command, error) {
	if useRequestID == "" {
		return tx.Command{}, fmt.Errorf("%w: refund without the use's request_id", tx.ErrInvalid)
	}
	if _, ok := RefundReasonName(reason); !ok {
		return tx.Command{}, fmt.Errorf("%w: refund reason %v", tx.ErrInvalid, reason)
	}
	cmd, err := tx.NewServerCommand(tx.ScopeCharacter, character, account, pb.AssetOperation_ASSET_OPERATION_ITEM_USE_REFUND,
		RefundRequestID(useRequestID), &pb.ItemUseRefund{UseRequestId: useRequestID}, now)
	if err != nil {
		return tx.Command{}, err
	}
	cmd.Payload = &pb.ItemUseRefund{UseRequestId: useRequestID, Reason: reason}
	return cmd, nil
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
// view; FAILED_RETRYABLE ASSET_REQUEST_UNKNOWN (not stored) while the
// character has no stored result of that use, which may not have committed
// yet (ISS-284); REJECTED ASSET_NOT_FOUND when that use finished without
// consuming anything (no refund needed); BAG_ITEM_NOT_USABLE when the item is
// not a channelled position transfer (use_kind RETURN_CAMP). When no bag
// stack takes it and the bag has no free slot it goes to the reward stash:
// SUCCESS with the bag and PENDING_CLAIMS views and one grant line (总指挥
// 2026-12-30); only without a stash wired is it BAG_FULL (asset.refund.failed
// is then emitted once, ISS-277②). The reason (ISS-275① 补充) goes into the
// refund's ledger rows and the failure event. A repeated call returns the
// stored result, also when its reason differs (idempotency is by the
// derived request ID). The error is only a malformed request (empty
// useRequestID, UNSPECIFIED or unknown reason: tx.ErrInvalid, the
// INVALID_ARGUMENT of a request), nothing is submitted then.
func (r *Refunder) RefundChannelledUse(ctx context.Context, character, account int64,
	useRequestID string, reason pb.RefundReason) (*pb.AssetCommandResult, error) {
	cmd, err := NewUseRefundCommand(character, account, useRequestID, reason, r.clock.Now())
	if err != nil {
		return nil, err
	}
	return r.exec.Execute(ctx, cmd).Result, nil
}

// refund is the ITEM_USE_REFUND handler. The piece goes back where it
// fits first (ISS-277①): merged into the original stack when it is still
// in the bag, else into the first bag stack of the same template, binding
// and bound owner, source class (so test mark), lock state and expiry
// with room, with a MERGED_IN ledger row; else a new one-piece stack in
// the lowest free bag slot keeping those attributes, with a CREATED row.
// Both rows carry the derived request ID and the root event
// compensation:<use's request ID> and the reason's short name in the
// reason column; a merge emits asset.instance.merged_in with source type
// COMPENSATION (ISS-278). With no room at all the new stack is created in
// the reward stash (Deps.Stash, 总指挥 2026-12-30); without a stash it is
// BAG_FULL and asset.refund.failed is emitted after the refusal is stored
// (ISS-277②).
// An UNSPECIFIED or unknown reason is INVALID_ARGUMENT.
func (h handlers) refund(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	p, ok := w.Cmd.Payload.(*pb.ItemUseRefund)
	if !ok || p.GetUseRequestId() == "" || w.Cmd.RequestID != RefundRequestID(p.GetUseRequestId()) {
		return invalid()
	}
	reason, named := RefundReasonName(p.GetReason())
	if !named {
		return invalid()
	}
	c := h.begin(w)
	c.op.RootEventID = refundRoot + p.GetUseRequestId()
	c.op.Reason = reason
	// Event source kept apart from the instance source (ISS-278): a new
	// refunded stack keeps the original source_class (so its test mark),
	// its created event reports COMPENSATION, which is not new production.
	c.op.EventSourceType = refundSource
	orig, found, err := c.st.ConsumedBy(ctx, w.Cmd.Actor, p.GetUseRequestId())
	if err != nil {
		return tx.Outcome{}, fmt.Errorf("inventory: refund of %q: %w", p.GetUseRequestId(), err)
	}
	if !found {
		return c.unconsumed(ctx, p.GetUseRequestId())
	}
	if orig.Kind != instance.KindStack || h.d.Stacks.UseKind(orig.TemplateID) != useKindReturnCamp {
		return reject(pb.ErrorCode_ERROR_CODE_BAG_ITEM_NOT_USABLE)
	}
	return c.placeRefund(ctx, h.d, orig, p.GetUseRequestId())
}

// unconsumed answers a refund whose use consumed nothing it can see
// (ISS-284, 总指挥 2026-12-10): while the use has no stored result under
// this character it may still be on its way (or another character's, or
// never sent), so the refund is FAILED_RETRYABLE ASSET_REQUEST_UNKNOWN and
// nothing is stored; the world resends a bounded number of times. A use
// that finished without consuming (refused, failed, or not a use) needs no
// refund: REJECTED ASSET_NOT_FOUND, stored. The character lock the use
// also takes keeps it from committing between the two reads.
func (c *cmdCtx) unconsumed(ctx context.Context, useRequestID string) (tx.Outcome, error) {
	_, finished, err := c.w.ResultOf(ctx, tx.Key{Scope: tx.ScopeCharacter, Actor: c.w.Cmd.Actor, RequestID: useRequestID})
	if err != nil {
		return tx.Outcome{}, fmt.Errorf("inventory: refund: result of %q: %w", useRequestID, err)
	}
	if !finished {
		return tx.Retry(pb.ErrorCode_ERROR_CODE_ASSET_REQUEST_UNKNOWN), nil
	}
	return reject(pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND)
}

// placeRefund puts the refunded piece back: merged into a stack that
// takes it, else a new stack in the lowest free bag slot, else a new
// stack in the reward stash; without a stash BAG_FULL with the refund
// failure queued for after the refusal.
func (c *cmdCtx) placeRefund(ctx context.Context, d Deps, orig instance.Item,
	useRequestID string) (tx.Outcome, error) {
	stacks := d.Stacks
	bagKind := pb.ContainerKind_CONTAINER_KIND_BAG
	bag, ok, err := c.st.ContainerOf(ctx, c.w.Cmd.Actor, c.w.Cmd.Account, KindBag)
	if err != nil {
		return tx.Outcome{}, err
	}
	if !ok {
		return reject(pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND)
	}
	items, err := c.st.ItemsIn(ctx, bag.ID)
	if err != nil {
		return tx.Outcome{}, fmt.Errorf("inventory: bag %d: %w", bag.ID, err)
	}
	if limit, known := stacks.StackLimit(orig.TemplateID); known {
		if into, found := refundTarget(orig, items, limit); found {
			if _, err := instance.MergeIn(ctx, c.st, c.op, into.ID, into.Version, refundAmount, limit,
				refundSource); err != nil {
				return c.fail(ctx, err, bagKind)
			}
			return c.done(ctx, bagKind)
		}
	}
	slot, free := lowestFreeSlot(bag.Capacity, items)
	if !free && d.Stash != nil {
		return c.stashRefund(ctx, d.Stash, refundPiece(c, orig))
	}
	if !free {
		test, err := accountTest(ctx, d.Tests, c.w.Cmd.Account)
		if err != nil {
			return tx.Outcome{}, err
		}
		c.w.EmitOnRefusal(refundFailed(c.w.Cmd.Actor, orig, useRequestID, c.op.RootEventID, c.op.Reason, test))
		return reject(pb.ErrorCode_ERROR_CODE_BAG_FULL)
	}
	it := refundPiece(c, orig)
	it.Place = instance.InSlot(instance.LocBag, bag.ID, KindBag, slot, c.w.Cmd.Actor)
	if _, err := instance.Create(ctx, c.st, c.op, it, nil); err != nil {
		return c.fail(ctx, err, bagKind)
	}
	return c.done(ctx, bagKind)
}

// refundPiece is the new one-piece stack a refund creates: the original's
// template, binding and bound owner (never reset), source class, test mark
// (ISS-407: never cleared) and expiry, rooted at the refund; the caller
// sets its place.
func refundPiece(c *cmdCtx, orig instance.Item) instance.Item {
	return instance.Item{ID: int64(c.w.IDs.Next()), Kind: instance.KindStack, TemplateID: orig.TemplateID,
		Amount: refundAmount, Binding: orig.Binding, BoundOwnerID: orig.BoundOwnerID, Source: orig.Source,
		RootEventID: c.op.RootEventID, ExpiresAt: orig.ExpiresAt, TestMark: orig.TestMarked()}
}

// stashRefund creates the refunded piece in the reward stash when the bag
// has no room (总指挥 2026-12-30: not lost, to pending claims), in this
// transaction: SUCCESS with the bag and the stash views (kinds CONTAINERS
// and PENDING_CLAIMS) and the piece's grant line. No asset.refund.failed:
// nothing failed; the created event (location PENDING_CLAIM, source type
// COMPENSATION) records it.
func (c *cmdCtx) stashRefund(ctx context.Context, stash RefundOverflow, it instance.Item) (tx.Outcome, error) {
	pending, grant, err := stash.StashRefund(ctx, c.w, c.op, it)
	if err != nil {
		return c.fail(ctx, fmt.Errorf("inventory: refund to the stash: %w", err))
	}
	v, err := c.views(ctx, pb.ContainerKind_CONTAINER_KIND_BAG)
	if err != nil {
		return tx.Outcome{}, err
	}
	withPending(v, pending)
	for _, ev := range c.op.Events() {
		c.w.Emit(ev)
	}
	return tx.Success(v, grant), nil
}

// withPending adds the stash part of src (entries, their items and stacks,
// the PENDING_CLAIMS kind) to the container view v.
func withPending(v, src *pb.AssetViewSync) {
	v.Items = append(v.Items, src.GetItems()...)
	v.Stacks = append(v.Stacks, src.GetStacks()...)
	v.PendingClaims = src.GetPendingClaims()
	v.KindsIncluded = append(v.KindsIncluded, pb.AssetViewKind_ASSET_VIEW_KIND_PENDING_CLAIMS)
}

// refundTarget picks the bag stack the refund merges into: the original
// stack when it is still there, else the first by slot of the same
// template, binding and bound owner, source class, lock state and expiry
// whose amount is below the single-slot limit.
func refundTarget(orig instance.Item, items []instance.Item, limit int64) (instance.Item, bool) {
	var first instance.Item
	found := false
	for _, it := range items {
		if !takesRefund(orig, it, limit) {
			continue
		}
		if it.ID == orig.ID {
			return it, true
		}
		if !found {
			first, found = it, true
		}
	}
	return first, found
}

// takesRefund: a live stack of the refunded piece's attributes with room.
func takesRefund(orig, it instance.Item, limit int64) bool {
	return it.Kind == instance.KindStack && !it.Place.Location.Terminal() && it.TemplateID == orig.TemplateID &&
		it.Binding == orig.Binding && it.BoundOwnerID == orig.BoundOwnerID && it.Source.Class == orig.Source.Class &&
		it.TestMarked() == orig.TestMarked() && it.Locked == orig.Locked && it.ExpiresAt.Equal(orig.ExpiresAt) && it.Amount+refundAmount <= limit
}

// lowestFreeSlot is the lowest slot below capacity no item occupies; the
// character lock keeps it free until the commit.
func lowestFreeSlot(capacity int, items []instance.Item) (int, bool) {
	taken := make(map[int]bool, len(items))
	for _, it := range items {
		taken[it.Place.Slot] = true
	}
	for s := 0; s < capacity; s++ {
		if !taken[s] {
			return s, true
		}
	}
	return 0, false
}

// EventRefundFailed is the audit event of a refund that found no room
// (ISS-277②; telemetry/events.yaml), for customer service to reissue.
const EventRefundFailed = "asset.refund.failed"

// The test mark is the instance's or the account's (accountTest, ISS-285).
func refundFailed(character int64, orig instance.Item, useRequestID, root, reason string, accountTest bool) telemetry.Event {
	return telemetry.Event{Name: EventRefundFailed, Class: telemetry.ClassAudit, Character: character,
		TestMarked: orig.TestMarked() || accountTest, RootEventID: root, Fields: []telemetry.Field{
			telemetry.Int("character_id", character), telemetry.String("template_id", orig.TemplateID),
			telemetry.String("use_request_id", useRequestID), telemetry.String("reason", reason),
			telemetry.String("failure", refundFailureBagFull)}}
}

// accountTest reads the account's test mark (ISS-285); false without a
// reader. A failed read fails the command (nothing is stored; the world
// resends the refund) rather than auditing a test account as formal.
func accountTest(ctx context.Context, tests TestAccounts, account int64) (bool, error) {
	if tests == nil {
		return false, nil
	}
	test, err := tests.IsTestAccount(ctx, account)
	if err != nil {
		return false, fmt.Errorf("inventory: refund: test mark of account %d: %w", account, err)
	}
	return test, nil
}

// refundFailureBagFull is the failure field of a refund with no room; the
// world's UNRESOLVED (retries exhausted) is the other value (ISS-284).
const refundFailureBagFull = "BAG_FULL"
