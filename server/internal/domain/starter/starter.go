// Package starter is the starter weapon (ISS-305① 总指挥 2026-12-14):
// until the tutorial quests ship, every character gets its class's QR-E
// weapon (02_requirements/25 §3) in its bag once, through the server-only
// asset command ASSET_OPERATION_STARTER_GRANT.
//
// The grant is a formal asset command: one transaction through the asset
// executor, idempotent by the character's fixed request ID
// starter:<character_id>:qr_e, the instance written with the CREATED ledger
// row under source class STARTER. "Already granted" is read from that
// ledger row, not from possession: a sold or salvaged weapon is not
// replaced. A character already holding a class weapon (bag, equipped,
// character warehouse, account warehouse) gets nothing. The weapon goes to
// the bag, never straight to the equipment slot: equipping is P2-B07's
// validated command.
package starter

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/assetview"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
)

const (
	// grantKey names this grant in the request ID: the MQ101 QR-E weapon.
	grantKey = "qr_e"
	// sourceClass is the instance's source_class (not a test mark).
	sourceClass = "STARTER"
	bagKind     = "BAG"
)

// RequestID is the character's fixed starter request ID (总指挥 2026-12-14
// a): it is also the grant's business ID and generating root event.
func RequestID(character int64) string {
	return "starter:" + strconv.FormatInt(character, 10) + ":" + grantKey
}

// GenEvent is the weapon's generation event (RNG_GEN stream key), derived
// from the character alone (总指挥 2026-12-14): the FNV-64a hash of the
// fixed request ID, so a retry rolls the same affix. It is the key of a
// platform RNG_GEN stream, not a random source itself.
func GenEvent(character int64) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(RequestID(character))) // hash.Hash.Write never fails
	return h.Sum64()
}

// Deps are the handler's collaborators.
type Deps struct {
	Kits bind.StarterKits
	Item item.Params
	// Stash takes the weapon when the bag has no free slot (总指挥
	// 2026-12-30: domain/reward.RefundStash, the reward stash), so a full
	// bag never turns the one-off grant into a stored refusal. nil keeps
	// the BAG_FULL refusal (offline tests).
	Stash Overflow
}

// Overflow creates a new piece that does not fit the bag in the reward
// stash (pending claims) inside the command's transaction, through op (its
// CREATED ledger row and created event), and returns the stash view and
// the piece's grant line. domain/reward implements it.
type Overflow interface {
	StashNew(ctx context.Context, w *tx.Work, op *instance.Op, it instance.Item, eq *instance.Equipment) (*pb.AssetViewSync, *pb.RewardGrant, error)
}

// Register adds the STARTER_GRANT handler to reg.
func Register(reg *tx.Registry, d Deps) error {
	if len(d.Kits) == 0 {
		return errors.New("starter: Register needs starter kits")
	}
	h := handler{d: d}
	return reg.Register(tx.Handler{Operation: pb.AssetOperation_ASSET_OPERATION_STARTER_GRANT, Scope: tx.ScopeCharacter,
		ServerOnly: true, Events: []string{instance.EventCreated}, Codes: codes, Locks: locks, Run: h.run})
}

// codes are the refusals the grant may answer with.
var codes = []pb.ErrorCode{pb.ErrorCode_ERROR_CODE_BAG_FULL, pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND,
	pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT}

// locks: the character, which every bag command of the character takes, so
// the free slot read inside the transaction stays free until the commit.
func locks(c tx.Command) ([]tx.LockKey, error) {
	return []tx.LockKey{{Type: tx.ResCharacter, ID: c.Actor}}, nil
}

type handler struct{ d Deps }

func (h handler) run(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	req, ok := w.Cmd.Payload.(*pb.StarterGrant)
	kit, known := h.d.Kits[build.ClassID(req.GetClassId())]
	if !ok || !known || kit.Bundle != req.GetBundleId() {
		return tx.FailFinal(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT), nil
	}
	st := itemdb.New(w.Tx)
	actor, root := w.Cmd.Actor, RequestID(w.Cmd.Actor)
	granted, err := st.LedgerCreated(ctx, tx.OperationName(w.Cmd.Operation), root)
	if err != nil || granted {
		return h.done(ctx, w, nil, nil, err)
	}
	held, err := st.HoldsEquipment(ctx, actor, w.Cmd.Account, templateIDs(kit.Weapons))
	if err != nil || held {
		return h.done(ctx, w, nil, nil, err)
	}
	slot, bagID, out, err := freeSlot(ctx, st, actor, w.Cmd.Account)
	full := out != nil && out.Code == pb.ErrorCode_ERROR_CODE_BAG_FULL && h.d.Stash != nil
	if (out != nil && !full) || err != nil {
		return deref(out), err
	}
	eq, err := h.generate(kit, GenEvent(actor), actor)
	if err != nil {
		return tx.Outcome{}, err
	}
	op := &instance.Op{RequestID: w.Cmd.RequestID, RootEventID: root, BusinessType: tx.OperationName(w.Cmd.Operation),
		BusinessID: root, ConfigHash: w.ConfigHash, Character: actor, Account: w.Cmd.Account, Now: w.Now, IDs: w.IDs}
	it := instance.Item{ID: int64(w.IDs.Next()), Kind: instance.KindEquipment, TemplateID: string(kit.Template), Amount: 1,
		Binding: instance.BoundToCharacter, BoundOwnerID: actor, Source: instance.Source{Class: sourceClass, EventID: root},
		RootEventID: root, Place: instance.InSlot(instance.LocBag, bagID, bagKind, slot, actor)}
	if full {
		return h.stash(ctx, w, op, it, eq, kit)
	}
	if _, err := instance.Create(ctx, st, op, it, eq); err != nil {
		return fail(err)
	}
	g := &pb.RewardGrant{NameKey: kit.NameKey, Amount: 1, Bound: true, RefId: string(kit.Template),
		IconAssetId: kit.IconAssetID}
	return h.done(ctx, w, op, g, nil)
}

// stash creates the weapon in the reward stash because the bag is full:
// SUCCESS with the bag and PENDING_CLAIMS views and the grant line (the
// same line as a bag grant); binding, source and ledger as for a bag grant.
func (h handler) stash(ctx context.Context, w *tx.Work, op *instance.Op, it instance.Item, eq *instance.Equipment,
	kit bind.StarterClass) (tx.Outcome, error) {
	pending, g, err := h.d.Stash.StashNew(ctx, w, op, it, eq)
	if err != nil {
		return fail(fmt.Errorf("starter: grant to the stash: %w", err))
	}
	g.NameKey, g.IconAssetId = kit.NameKey, kit.IconAssetID
	out, err := h.done(ctx, w, op, g, nil)
	if err != nil {
		return out, err
	}
	v := out.Views
	v.Items = append(v.Items, pending.GetItems()...)
	v.Stacks = append(v.Stacks, pending.GetStacks()...)
	v.PendingClaims = pending.GetPendingClaims()
	v.KindsIncluded = append(v.KindsIncluded, pb.AssetViewKind_ASSET_VIEW_KIND_PENDING_CLAIMS)
	return out, nil
}

func templateIDs(ts []build.TemplateID) []string {
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = string(t)
	}
	return out
}

// freeSlot is the bag's first free slot; a full bag is BAG_FULL.
func freeSlot(ctx context.Context, st *itemdb.Store, character, account int64) (int, int64, *tx.Outcome, error) {
	bag, ok, err := st.ContainerOf(ctx, character, account, bagKind)
	if err != nil {
		return 0, 0, nil, err
	}
	if !ok {
		out := tx.Reject(pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND)
		return 0, 0, &out, nil
	}
	items, err := st.ItemsIn(ctx, bag.ID)
	if err != nil {
		return 0, 0, nil, fmt.Errorf("starter: bag %d: %w", bag.ID, err)
	}
	taken := make(map[int]bool, len(items))
	for _, it := range items {
		taken[it.Place.Slot] = true
	}
	for s := range bag.Capacity {
		if !taken[s] {
			return s, bag.ID, nil, nil
		}
	}
	out := tx.Reject(pb.ErrorCode_ERROR_CODE_BAG_FULL)
	return 0, 0, &out, nil
}

// done answers SUCCESS with the bag view (and the grant line when one was
// made) and queues the primitives' events for after the commit.
func (h handler) done(ctx context.Context, w *tx.Work, op *instance.Op, g *pb.RewardGrant, err error) (tx.Outcome, error) {
	if err != nil {
		return tx.Outcome{}, err
	}
	v, err := assetview.Containers(ctx, w.Tx, w.Cmd.Actor, w.Cmd.Account, []pb.ContainerKind{pb.ContainerKind_CONTAINER_KIND_BAG})
	if err != nil {
		return tx.Outcome{}, fmt.Errorf("starter: views: %w", err)
	}
	if op == nil {
		return tx.Success(v), nil
	}
	for _, ev := range op.Events() {
		w.Emit(ev)
	}
	return tx.Success(v, g), nil
}

func deref(o *tx.Outcome) tx.Outcome {
	if o == nil {
		return tx.Outcome{}
	}
	return *o
}

// fail maps a primitive error: an unknown stored location freezes the path
// (TX-014), business errors are REJECTED with their code, anything else is
// an error the executor answers as retryable.
func fail(err error) (tx.Outcome, error) {
	if errors.Is(err, instance.ErrUnknownLocation) {
		return tx.Outcome{}, fmt.Errorf("%w: %w", tx.ErrInvariant, err)
	}
	code := instance.Code(err)
	if code == pb.ErrorCode_ERROR_CODE_INTERNAL {
		return tx.Outcome{}, err
	}
	return tx.Reject(code), nil
}
