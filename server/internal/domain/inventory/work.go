package inventory

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/assetview"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
)

// cmdCtx is one bag command inside the executor's transaction: the item
// store over that transaction and the primitives' op.
type cmdCtx struct {
	w  *tx.Work
	st *itemdb.Store
	op *instance.Op
}

func begin(w *tx.Work) *cmdCtx {
	return &cmdCtx{w: w, st: itemdb.New(w.Tx), op: &instance.Op{RequestID: w.Cmd.RequestID, RootEventID: w.RootEventID,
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
	v, err := assetview.Containers(ctx, c.w.Tx, c.w.Cmd.Actor, c.w.Cmd.Account, kinds)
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
