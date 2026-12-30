package inventory

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/assetview"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
)

// Store is what the handlers need of the item store inside the command's
// transaction: the primitives' store plus the unlocked reads. Production
// uses itemdb.Store over the executor's transaction.
type Store interface {
	instance.Store
	// ContainerOf reads the owner's container of a kind; false when none.
	ContainerOf(ctx context.Context, character, account int64, kind string) (itemdb.ContainerRow, bool, error)
	// ItemsIn reads the live instances of a container, by slot.
	ItemsIn(ctx context.Context, containerID int64) ([]instance.Item, error)
	// ItemAt is the instance in a grid slot; 0 when free.
	ItemAt(ctx context.Context, containerID int64, slot int) (int64, error)
	// LastEventAt is when the instance last had a ledger row of a type.
	LastEventAt(ctx context.Context, itemID int64, eventType string) (time.Time, bool, error)
	// ConsumedBy is the instance a committed ITEM_USE of the character
	// consumed; false when that use does not exist or did not succeed.
	ConsumedBy(ctx context.Context, character int64, requestID string) (instance.Item, bool, error)
	// LoadEquipment reads an equipment instance's generation input.
	LoadEquipment(ctx context.Context, itemID int64) (instance.Equipment, error)
	// Wearer reads a character's class and realm node (P2-B07).
	Wearer(ctx context.Context, character int64) (string, int, error)
	// LockLifecycle reads a character's lifecycle state under a share lock
	// held to the end of the transaction (P2-B08).
	LockLifecycle(ctx context.Context, character int64) (string, error)
}

// ViewReader reads the actor's containers of the given kinds inside the
// command's transaction, after the change.
type ViewReader func(ctx context.Context, w *tx.Work, kinds []pb.ContainerKind) (*pb.AssetViewSync, error)

// dbStore and dbViews are the production defaults of Deps.Store and
// Deps.Views.
func dbStore(w *tx.Work) Store { return itemdb.New(w.Tx) }

func dbViews(ctx context.Context, w *tx.Work, kinds []pb.ContainerKind) (*pb.AssetViewSync, error) {
	return assetview.Containers(ctx, w.Tx, w.Cmd.Actor, w.Cmd.Account, kinds)
}

// cmdCtx is one bag command inside the executor's transaction: the item
// store over that transaction, the view reader and the primitives' op.
type cmdCtx struct {
	w    *tx.Work
	st   Store
	read ViewReader
	op   *instance.Op
}

func (h handlers) begin(w *tx.Work) *cmdCtx {
	return &cmdCtx{w: w, st: h.d.Store(w), read: h.d.Views, op: &instance.Op{RequestID: w.Cmd.RequestID, RootEventID: w.RootEventID,
		BusinessType: tx.OperationName(w.Cmd.Operation), BusinessID: w.Cmd.RequestID, ConfigHash: w.ConfigHash,
		Character: w.Cmd.Actor, Account: w.Cmd.Account, Now: w.Now, IDs: w.IDs}}
}

// invalid is a malformed body: FAILED_FINAL INVALID_ARGUMENT, nothing runs.
func invalid() (tx.Outcome, error) {
	return tx.FailFinal(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT), nil
}

func reject(code pb.ErrorCode) (tx.Outcome, error) { return tx.Reject(code), nil }

// kindName is the containers.kind of a protocol container kind.
func kindName(k pb.ContainerKind) string { return strings.TrimPrefix(k.String(), "CONTAINER_KIND_") }

// gridKind reports the containers whose items sit in numbered slots.
func gridKind(k pb.ContainerKind) bool {
	switch k {
	case pb.ContainerKind_CONTAINER_KIND_BAG, pb.ContainerKind_CONTAINER_KIND_QUEST_BAG,
		pb.ContainerKind_CONTAINER_KIND_CHAR_WAREHOUSE, pb.ContainerKind_CONTAINER_KIND_ACCOUNT_WAREHOUSE:
		return true
	}
	return false
}

func parseID(s string) (int64, bool) {
	v, err := strconv.ParseInt(s, 10, 64)
	return v, err == nil && v > 0
}

// target parses an ID of the body that must also be listed in target_ids
// (asset_commands.proto: a mismatch is an invalid argument).
func (c *cmdCtx) target(s string) (int64, bool) {
	id, ok := parseID(s)
	return id, ok && slices.Contains(c.w.Cmd.TargetIDs, id)
}

// expected returns the client's expected versions by object ID.
func (c *cmdCtx) expected() map[int64]int64 {
	out := map[int64]int64{}
	for _, e := range c.w.Cmd.Body.GetExpectedVersions() {
		if id, ok := parseID(e.GetTargetId()); ok {
			out[id] = int64(e.GetVersion())
		}
	}
	return out
}

// owns: the instance belongs to the acting character, or sits in its
// account's warehouse.
func (c *cmdCtx) owns(it instance.Item) bool {
	p := it.Place
	return (p.OwnerChar != 0 && p.OwnerChar == c.w.Cmd.Actor) ||
		(p.OwnerAccount != 0 && p.OwnerAccount == c.w.Cmd.Account && p.Location == instance.LocAccountWarehouse)
}

// lockOwned locks one instance of the actor; ok is false (with the
// outcome to answer) when it is missing or someone else's.
func (c *cmdCtx) lockOwned(ctx context.Context, id int64) (instance.Item, *tx.Outcome, error) {
	got, err := c.st.Lock(ctx, id)
	if err != nil {
		out, ferr := c.fail(ctx, err)
		return instance.Item{}, &out, ferr
	}
	it := got[id]
	if !c.owns(it) {
		out := tx.Reject(pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND)
		return it, &out, nil
	}
	return it, nil, nil
}

// views reads the given containers after the change, in the transaction.
func (c *cmdCtx) views(ctx context.Context, kinds ...pb.ContainerKind) (*pb.AssetViewSync, error) {
	v, err := c.read(ctx, c.w, kinds)
	if err != nil {
		return nil, fmt.Errorf("inventory: views: %w", err)
	}
	return v, nil
}

// done answers SUCCESS with the changed containers and queues the
// primitives' events for after the commit.
func (c *cmdCtx) done(ctx context.Context, kinds ...pb.ContainerKind) (tx.Outcome, error) {
	v, err := c.views(ctx, kinds...)
	if err != nil {
		return tx.Outcome{}, err
	}
	for _, ev := range c.op.Events() {
		c.w.Emit(ev)
	}
	return tx.Success(v), nil
}

// fail maps a primitive error: a stale version is REJECTED with the
// current containers (§17), an unknown stored location freezes the path
// (TX-014), business errors are REJECTED with their code, anything else
// is an error the executor answers as retryable.
func (c *cmdCtx) fail(ctx context.Context, err error, kinds ...pb.ContainerKind) (tx.Outcome, error) {
	var ve *instance.VersionError
	switch {
	case errors.As(err, &ve):
		out := tx.Reject(pb.ErrorCode_ERROR_CODE_ASSET_STALE_VERSION)
		if len(kinds) > 0 {
			v, verr := c.views(ctx, kinds...)
			if verr != nil {
				return tx.Outcome{}, verr
			}
			out.Views = v
		}
		return out, nil
	case errors.Is(err, instance.ErrUnknownLocation):
		return tx.Outcome{}, fmt.Errorf("%w: %w", tx.ErrInvariant, err)
	}
	code := instance.Code(err)
	if code == pb.ErrorCode_ERROR_CODE_INTERNAL {
		return tx.Outcome{}, err
	}
	return tx.Reject(code), nil
}
