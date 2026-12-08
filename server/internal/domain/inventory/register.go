package inventory

import (
	"errors"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// StackLimits gives a stack template's single-slot limit
// (item_templates.stack_limit_count, 15 §6.1); false for an unknown
// template.
type StackLimits interface {
	StackLimit(template string) (int64, bool)
}

// Deps are the handlers' collaborators.
type Deps struct {
	Stacks StackLimits
	// SortKeys is the ContainerSort order (Rules.SortKeys).
	SortKeys []string
}

// Register adds the bag command handlers to reg.
func Register(reg *tx.Registry, d Deps) error {
	if d.Stacks == nil || len(d.SortKeys) == 0 {
		return errors.New("inventory: Register needs Stacks and SortKeys")
	}
	order, err := SortOrder(d.SortKeys)
	if err != nil {
		return err
	}
	h := handlers{d: d, order: order}
	moved := []string{instance.EventMoved}
	codes := []pb.ErrorCode{pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND, pb.ErrorCode_ERROR_CODE_ASSET_STALE_VERSION,
		pb.ErrorCode_ERROR_CODE_BAG_SLOT_INVALID, pb.ErrorCode_ERROR_CODE_BAG_FULL, pb.ErrorCode_ERROR_CODE_ASSET_TERMINAL}
	for _, x := range []tx.Handler{
		{Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_MOVE, Events: moved, Codes: codes, Run: h.move},
		{Operation: pb.AssetOperation_ASSET_OPERATION_STACK_SPLIT, Events: moved,
			Codes: append(codes, pb.ErrorCode_ERROR_CODE_BAG_SPLIT_AMOUNT_INVALID, pb.ErrorCode_ERROR_CODE_BAG_STACK_MISMATCH), Run: h.split},
		{Operation: pb.AssetOperation_ASSET_OPERATION_CONTAINER_SORT, Events: moved, Codes: codes, Run: h.sort},
	} {
		x.Scope, x.Locks = tx.ScopeCharacter, bagLocks
		if err := reg.Register(x); err != nil {
			return err
		}
	}
	return nil
}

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
	case b.GetContainerSort() != nil:
		return b.GetContainerSort().GetContainer() == acct
	}
	return false
}
