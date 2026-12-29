package inventory

import (
	"context"
	"errors"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// StackTemplates gives a stack template's single-slot limit
// (item_templates.stack_limit_count, 15 §6.1) and category
// (item_templates.category: MATERIAL, CONSUMABLE, QUEST_ITEM); false for an
// unknown template.
type StackTemplates interface {
	StackLimit(template string) (int64, bool)
	Category(template string) (string, bool)
	// Droppable is item_templates.droppable; false for an unknown template.
	Droppable(template string) bool
	// UseClosed marks a consumable whose use is not open yet
	// (item_templates.use_closed, until P2-A16 adds channels and cooldowns);
	// true for an unknown template.
	UseClosed(template string) bool
	// UseKind is item_templates.use_kind (RECOVER_HP, RETURN_CAMP, …);
	// empty for a template without one or an unknown template.
	UseKind(template string) string
}

// Deps are the handlers' collaborators.
type Deps struct {
	Stacks StackTemplates
	// UnlockCooldown is how long after an unlock irreversible commands are
	// refused (15 §6.2; Rules.UnlockCooldown).
	UnlockCooldown time.Duration
	// SortKeys is the ContainerSort order (Rules.SortKeys).
	SortKeys []string
	// Store opens the item store over a command's transaction; nil is the
	// database store (itemdb). Views reads the result views; nil is
	// assetview. Offline tests give in-memory ones.
	Store func(*tx.Work) Store
	Views ViewReader
	// Tests reads the account test mark (persist/accountdb.Store
	// .IsTestAccount): the refund failure audit carries the account's mark
	// besides the instance's (ISS-285). nil marks by the instance only.
	Tests TestAccounts
	// Stash takes a refund that finds no room in the bag (总指挥
	// 2026-12-30: domain/reward.RefundStash, the reward stash). nil keeps
	// the old refusal (BAG_FULL with asset.refund.failed), for offline
	// tests and wirings without the stash.
	Stash RefundOverflow
}

// RefundOverflow creates a refunded piece that does not fit the bag into
// the reward stash (pending claims) inside the refund's transaction,
// through op (its CREATED ledger row and created event), and returns the
// stash view and the grant line of the piece. domain/reward implements it.
type RefundOverflow interface {
	StashRefund(ctx context.Context, w *tx.Work, op *instance.Op, it instance.Item) (*pb.AssetViewSync, *pb.RewardGrant, error)
}

// TestAccounts reads accounts.is_test (DEC-2026-151①, ISS-285).
type TestAccounts interface {
	IsTestAccount(ctx context.Context, accountID int64) (bool, error)
}

// Register adds the bag command handlers to reg.
func Register(reg *tx.Registry, d Deps) error {
	if d.Stacks == nil || len(d.SortKeys) == 0 || d.UnlockCooldown <= 0 {
		return errors.New("inventory: Register needs Stacks, SortKeys and a positive UnlockCooldown")
	}
	if d.Store == nil {
		d.Store = dbStore
	}
	if d.Views == nil {
		d.Views = dbViews
	}
	order, err := SortOrder(d.SortKeys)
	if err != nil {
		return err
	}
	h := handlers{d: d, order: order}
	moved, destroyed := []string{instance.EventMoved}, []string{instance.EventDestroyed}
	codes := []pb.ErrorCode{pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND, pb.ErrorCode_ERROR_CODE_ASSET_STALE_VERSION,
		pb.ErrorCode_ERROR_CODE_BAG_SLOT_INVALID, pb.ErrorCode_ERROR_CODE_BAG_FULL, pb.ErrorCode_ERROR_CODE_ASSET_TERMINAL}
	for _, x := range []tx.Handler{
		{Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_MOVE, Events: moved, Codes: codes, Run: h.move},
		{Operation: pb.AssetOperation_ASSET_OPERATION_STACK_SPLIT, Events: moved,
			Codes: append(codes, pb.ErrorCode_ERROR_CODE_BAG_SPLIT_AMOUNT_INVALID, pb.ErrorCode_ERROR_CODE_BAG_STACK_MISMATCH), Run: h.split},
		{Operation: pb.AssetOperation_ASSET_OPERATION_CONTAINER_SORT, Events: moved, Codes: codes, Run: h.sort},
		{Operation: pb.AssetOperation_ASSET_OPERATION_STACK_MERGE, Events: moved,
			Codes: append(codes, pb.ErrorCode_ERROR_CODE_BAG_STACK_MISMATCH), Run: h.merge},
		// Lock changes write a LOCKED/UNLOCKED ledger row and emit the
		// asset.instance.locked/unlocked BUSINESS events (ISS-265).
		{Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_LOCK, Events: []string{EventLocked}, Codes: codes, Run: h.lock},
		{Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_UNLOCK, Events: []string{EventUnlocked}, Codes: codes, Run: h.unlock},
		{Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_DISCARD, Events: destroyed, Codes: append(codes,
			pb.ErrorCode_ERROR_CODE_ASSET_ITEM_LOCKED, pb.ErrorCode_ERROR_CODE_ASSET_UNLOCK_COOLDOWN,
			pb.ErrorCode_ERROR_CODE_BAG_ITEM_NOT_DISCARDABLE, pb.ErrorCode_ERROR_CODE_BAG_SPLIT_AMOUNT_INVALID), Run: h.discard},
		{Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_USE, Events: destroyed, Codes: append(codes,
			pb.ErrorCode_ERROR_CODE_BAG_ITEM_NOT_USABLE, pb.ErrorCode_ERROR_CODE_BAG_SPLIT_AMOUNT_INVALID), Run: h.use},
		{Operation: pb.AssetOperation_ASSET_OPERATION_WAREHOUSE_DEPOSIT, Events: moved, Codes: append(codes, warehouseCodes...),
			Run: h.deposit},
		{Operation: pb.AssetOperation_ASSET_OPERATION_WAREHOUSE_WITHDRAW, Events: moved, Codes: append(codes, warehouseCodes...),
			Run: h.withdraw},
		// ISS-275①: server-only refund of a channelled position-transfer use;
		// a merge into an existing stack emits merged_in (ISS-278).
		{Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_USE_REFUND, ServerOnly: true,
			Events: []string{instance.EventCreated, instance.EventMergedIn, EventRefundFailed}, Codes: refundCodes,
			Run: h.refund},
	} {
		x.Scope, x.Locks = tx.ScopeCharacter, bagLocks
		if err := reg.Register(x); err != nil {
			return err
		}
	}
	return nil
}

// warehouseCodes are the extra refusals of deposit and withdrawal.
var warehouseCodes = []pb.ErrorCode{pb.ErrorCode_ERROR_CODE_WAREHOUSE_FULL, pb.ErrorCode_ERROR_CODE_WAREHOUSE_BINDING_FORBIDDEN,
	pb.ErrorCode_ERROR_CODE_WAREHOUSE_NOT_ALLOWED, pb.ErrorCode_ERROR_CODE_ASSET_ITEM_LOCKED, pb.ErrorCode_ERROR_CODE_BAG_SPLIT_AMOUNT_INVALID}

// refundCodes are the refusals of ITEM_USE_REFUND.
var refundCodes = []pb.ErrorCode{pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND, pb.ErrorCode_ERROR_CODE_BAG_ITEM_NOT_USABLE,
	pb.ErrorCode_ERROR_CODE_BAG_FULL, pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, pb.ErrorCode_ERROR_CODE_BAG_SLOT_INVALID,
	pb.ErrorCode_ERROR_CODE_ASSET_REQUEST_UNKNOWN}

type handlers struct {
	d     Deps
	order itemCompare
}

// bagLocks: the character (every bag command of one character serializes
// on it, so a slot's occupant found inside the transaction is covered), the
// account when the account warehouse is involved, and the target items.
func bagLocks(c tx.Command) ([]tx.LockKey, error) {
	keys := []tx.LockKey{{Type: tx.ResCharacter, ID: c.Actor}}
	if touchesAccount(c.Body) {
		keys = append(keys, tx.LockKey{Type: tx.ResAccount, ID: c.Account})
	}
	for _, it := range c.TargetIDs {
		keys = append(keys, tx.LockKey{Type: tx.ResItem, ID: it})
	}
	return keys, nil
}

func touchesAccount(b *pb.AssetCommand) bool {
	acct := pb.ContainerKind_CONTAINER_KIND_ACCOUNT_WAREHOUSE
	switch {
	case b.GetItemMove() != nil:
		return b.GetItemMove().GetToContainer() == acct
	case b.GetStackSplit() != nil:
		return b.GetStackSplit().GetToContainer() == acct
	case b.GetStackMerge() != nil:
		return true // either stack may sit in the account warehouse
	case b.GetContainerSort() != nil:
		return b.GetContainerSort().GetContainer() == acct
	case b.GetWarehouseDeposit() != nil:
		return b.GetWarehouseDeposit().GetWarehouse() == acct
	case b.GetWarehouseWithdraw() != nil:
		return b.GetWarehouseWithdraw().GetWarehouse() == acct
	}
	return false
}
