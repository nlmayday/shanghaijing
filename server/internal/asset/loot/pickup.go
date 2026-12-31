package loot

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/lootdb"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// EventPicked is the BUSINESS event of a committed pickup (06_data/03 §5;
// telemetry/events.yaml).
const EventPicked = "loot.instance.picked"

// pickupCodes are the refusals of PICKUP.
var pickupCodes = []pb.ErrorCode{pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, pb.ErrorCode_ERROR_CODE_LOOT_NOT_FOUND,
	pb.ErrorCode_ERROR_CODE_LOOT_PROTECTED, pb.ErrorCode_ERROR_CODE_LOOT_ALREADY_PICKED,
	pb.ErrorCode_ERROR_CODE_LOOT_EXPIRED, pb.ErrorCode_ERROR_CODE_BAG_FULL, pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND}

// Register adds the server-built PICKUP command to reg: character scope,
// one result per drop (sub key = drop ID), the character lock (so it runs
// after the character's other asset commands). overflow takes an
// owner-only drop claimed with a full bag (nil: such a claim is refused
// BAG_FULL and retried).
func Register(reg *tx.Registry, stacks StackTemplates, overflow Overflow, hooks ...PickupHook) error {
	if stacks == nil {
		return errors.New("loot: Register needs the stack templates")
	}
	h := pickupHandler{stacks: stacks, overflow: overflow, hooks: hooks}
	events := []string{instance.EventMoved, EventPicked}
	for _, k := range hooks {
		events = append(events, k.Emits()...)
	}
	return reg.Register(tx.Handler{Operation: pb.AssetOperation_ASSET_OPERATION_PICKUP, Scope: tx.ScopeCharacter,
		PerSubKey: true, ServerOnly: true,
		Locks: func(c tx.Command) ([]tx.LockKey, error) {
			return []tx.LockKey{{Type: tx.ResCharacter, ID: c.Actor}}, nil
		},
		Events: events, Codes: pickupCodes, Run: h.run, MergeSubKeys: mergePickups})
}

// PickupHook sees every pickup inside its transaction after the instance
// is in the bag (P2-B13: collect objectives). An error rolls the pickup
// back; the events it returns are emitted with the commit and must be
// among Emits.
type PickupHook interface {
	OnPickup(ctx context.Context, q tx.Querier, p Picked) ([]telemetry.Event, error)
	Emits() []string
}

// Overflow stores the instance of an owner-only drop (the tutorial weapon,
// ISS-331) claimed for its owner at its ground expiry when the owner's bag
// cannot hold it: the reward stash under the drop's entitlement (14 §7.2
// 背包满时直入教学暂存). It runs inside the pickup transaction, moves the
// instance (GROUND → PENDING_CLAIM) through op and returns the changed
// views. domain/reward implements it.
type Overflow interface {
	StashDrop(ctx context.Context, w *tx.Work, op *instance.Op, it instance.Item, entitlement int64) (*pb.AssetViewSync, error)
}

// Picked is one committed-to-be pickup as a hook sees it.
type Picked struct {
	Character   int64
	TemplateID  string
	Amount      int64
	RootEventID string
	RequestID   string
	At          time.Time
}

// NewPickupCommand builds the PICKUP command of one drop: request hash
// over the drop, sub key the drop ID, receipt time and tick from the loop,
// and the frame's drop order (stored with the result, ISS-409); an order
// that does not list the drop is malformed.
func NewPickupCommand(r lootplan.PickupRequest, account int64, now time.Time) (tx.Command, error) {
	drop := strconv.FormatInt(r.DropID, 10)
	if len(r.Order) > 0 && !slices.Contains(r.Order, drop) {
		return tx.Command{}, fmt.Errorf("%w: drop %s not in the request order", tx.ErrInvalid, drop)
	}
	if r.ReceivedUnixMs > 0 {
		now = time.UnixMilli(r.ReceivedUnixMs).UTC()
	}
	cmd, err := tx.NewServerCommand(tx.ScopeCharacter, r.CharacterID, account, pb.AssetOperation_ASSET_OPERATION_PICKUP,
		r.RequestID, &pb.PickupRequest{DropIds: []string{drop}}, now)
	if err != nil {
		return tx.Command{}, err
	}
	cmd.SubKey, cmd.Tick = drop, r.Tick
	if len(r.Order) > 0 {
		cmd.SubKeyOrder = slices.Clone(r.Order)
	}
	return cmd, nil
}

// Pickup commits one drop of a PickupRequest frame (port.GroundLoot):
// the AssetCommandResult with exactly one pickups entry. A resend of the
// same (character, request, drop) returns the stored result. A malformed
// request or a character without an account is a *Refusal; a failed
// account read is an error (outcome unknown). Each call records its stage
// latencies on Deps.Timer (timePickup, timeExec).
func (s *Service) Pickup(ctx context.Context, r lootplan.PickupRequest) (*pb.AssetCommandResult, error) {
	defer s.timePickup(r.HandedAt, s.d.Clock.Now())
	if r.CharacterID <= 0 || r.DropID <= 0 {
		return nil, refuse(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "pickup %+v", r)
	}
	acct, err := s.d.Accounts.AccountOf(ctx, r.CharacterID)
	if err != nil {
		return nil, fmt.Errorf("loot: pickup: account of %d: %w", r.CharacterID, err)
	}
	if acct == 0 {
		return nil, refuse(pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND, "pickup by character %d", r.CharacterID)
	}
	cmd, err := NewPickupCommand(r, acct, s.d.Clock.Now())
	if err != nil {
		return nil, refuse(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "pickup: %v", err)
	}
	start := s.d.Clock.Now()
	rep := s.d.Exec.Execute(ctx, cmd)
	s.timeExec(s.d.Clock.Now().Sub(start), rep.Stages)
	out := withPickup(rep.Result, r.DropID)
	if s.d.Decorate != nil && out.GetViews() != nil {
		s.d.Decorate(out.Views) // ISS-410: the same view decoration as the commit pool's answers
	}
	return out, nil
}

// timeExec records one executor call and the transaction stages it
// reached.
func (s *Service) timeExec(took time.Duration, st tx.Stages) {
	if s.d.Timer == nil {
		return
	}
	s.d.Timer.Exec(took)
	s.d.Timer.Transaction(st)
}

// timePickup records a Pickup call's queue (the loop's hand-out to the
// call starting) and total (the hand-out to now, the answer built). A
// request without a hand-out time has neither.
func (s *Service) timePickup(handed, started time.Time) {
	if s.d.Timer == nil || handed.IsZero() {
		return
	}
	s.d.Timer.Queue(started.Sub(handed))
	s.d.Timer.Total(s.d.Clock.Now().Sub(handed))
}

// withPickup adds the one pickups entry to a result (stored results carry
// at most the request's drop order, ISS-409; a replay gets it the same
// way). It returns a copy: the stored result is not changed.
func withPickup(res *pb.AssetCommandResult, drop int64) *pb.AssetCommandResult {
	out := proto.Clone(res).(*pb.AssetCommandResult)
	out.Pickups = []*pb.PickupItemResult{{DropId: strconv.FormatInt(drop, 10), Result: res.GetResult(),
		ErrorCode: res.GetErrorCode()}}
	return out
}

type pickupHandler struct {
	stacks   StackTemplates
	overflow Overflow
	hooks    []PickupHook
}

// run is the PICKUP transaction body: lock the drop row, check its state
// and protection at the commit time, put the instance in the bag.
func (h pickupHandler) run(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	p, ok := w.Cmd.Payload.(*pb.PickupRequest)
	if !ok || len(p.GetDropIds()) != 1 || p.GetDropIds()[0] != w.Cmd.SubKey {
		return tx.FailFinal(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT), nil
	}
	dropID, err := strconv.ParseInt(w.Cmd.SubKey, 10, 64)
	if err != nil || dropID <= 0 {
		return tx.FailFinal(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT), nil
	}
	d, found, err := lootdb.LockDrop(ctx, w.Tx, dropID)
	if err != nil {
		return tx.Outcome{}, err
	}
	if !found {
		return tx.Reject(pb.ErrorCode_ERROR_CODE_LOOT_NOT_FOUND), nil
	}
	if out, refused, err := h.refusal(ctx, w, d); refused || err != nil {
		return out, err
	}
	return h.take(ctx, w, d)
}

// refusal checks a locked drop at the commit time: closed, expired, or
// still protected for someone else. A drop the actor itself picked
// answers with its bag (the owner summary); anyone else learns nothing
// more than that it was taken.
func (h pickupHandler) refusal(ctx context.Context, w *tx.Work, d lootdb.Drop) (tx.Outcome, bool, error) {
	switch {
	case d.State == lootplan.StatePicked && d.PickedBy == w.Cmd.Actor:
		out := tx.Reject(pb.ErrorCode_ERROR_CODE_LOOT_ALREADY_PICKED)
		v, err := h.ownerView(ctx, w, d.ItemID)
		out.Views = v
		return out, true, err
	case d.State == lootplan.StatePicked:
		return tx.Reject(pb.ErrorCode_ERROR_CODE_LOOT_ALREADY_PICKED), true, nil
	case d.State == lootplan.StateExpired:
		return tx.Reject(pb.ErrorCode_ERROR_CODE_LOOT_EXPIRED), true, nil
	case !d.Live():
		return tx.Reject(pb.ErrorCode_ERROR_CODE_LOOT_NOT_FOUND), true, nil
	case protectedFrom(d, w.Cmd.Actor, w.Now):
		return tx.Reject(pb.ErrorCode_ERROR_CODE_LOOT_PROTECTED), true, nil
	case !w.Now.Before(d.ExpiresAt) && !d.OwnerOnly():
		// An owner-only drop past its expiry is claimed for its owner, not
		// destroyed (ISS-331): its owner's pickup still takes it.
		return tx.Reject(pb.ErrorCode_ERROR_CODE_LOOT_EXPIRED), true, nil
	}
	return tx.Outcome{}, false, nil
}

// protectedFrom: the drop is still in its protection window at now and
// the actor is not its owner. Party owners arrive with parties (P4); until
// then a party-owned drop is protected from everyone until it turns public.
// An owner-only drop (ISS-331) is protected from everyone else always.
func protectedFrom(d lootdb.Drop, actor int64, now time.Time) bool {
	owner := d.Owner.Kind == lootplan.OwnerCharacter && d.Owner.CharacterID == actor
	if d.OwnerOnly() {
		return !owner
	}
	if d.ProtectedUntil.IsZero() || !now.Before(d.ProtectedUntil) {
		return false
	}
	return !owner
}
