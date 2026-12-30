package tx

import (
	"context"
	"fmt"
	"slices"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// Handler is one command's declaration and implementation, the delivery
// items of §19: idempotency key (Scope, PerSubKey), lock objects (Locks),
// domain events (Events), error codes (Codes) and the transaction body
// (Run). The executor owns the transaction; Run never commits.
type Handler struct {
	Operation pb.AssetOperation
	Scope     Scope
	// PerSubKey: one result per sub key under one request_id (pickup: per drop).
	PerSubKey bool
	// ServerOnly: the command is built by the server (NewServerCommand); a
	// client command of this operation is FAILED_FINAL INVALID_ARGUMENT.
	ServerOnly bool
	// Locks lists the business locks of a command; the executor sorts them
	// into the global order and takes them before Run.
	Locks func(Command) ([]LockKey, error)
	// Events are the domain event names Run may emit.
	Events []string
	// NoEvents declares a command with no domain event at all (P2-B16
	// hotbar layout: no asset moves and the event catalogue has none), so
	// an empty Events is a decision, not an omission.
	NoEvents bool
	// Codes are the error codes Run may answer with.
	Codes []pb.ErrorCode
	Run   func(ctx context.Context, w *Work) (Outcome, error)
	// MergeSubKeys answers a result query by request_id alone for a
	// PerSubKey command (AssetResultQuery has no sub key; ISS-409): it
	// folds the request's stored sub-key results into one result. Nil for
	// commands without sub keys.
	MergeSubKeys func(requestID string, subs []SubResult) *pb.AssetCommandResult
}

// SubResult is one stored sub-key result of a request, as MergeSubKeys
// sees it. Result is the stored result itself; the merge must not change it.
type SubResult struct {
	SubKey      string
	CommittedAt time.Time
	Result      *pb.AssetCommandResult
}

// IdempotencyKey describes the handler's idempotency key.
func (h Handler) IdempotencyKey() string {
	key := "(character_id, request_id"
	if h.Scope == ScopeAccount {
		key = "(account_id, request_id"
	}
	if h.PerSubKey {
		key += ", sub_key"
	}
	return key + ")"
}

// Registry maps operations to handlers.
type Registry struct {
	byOp map[pb.AssetOperation]Handler
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry { return &Registry{byOp: map[pb.AssetOperation]Handler{}} }

// Register adds a handler after checking its declaration.
func (r *Registry) Register(h Handler) error {
	if err := h.check(); err != nil {
		return err
	}
	if _, dup := r.byOp[h.Operation]; dup {
		return fmt.Errorf("tx: %s registered twice", h.Operation)
	}
	r.byOp[h.Operation] = h
	return nil
}

func (h Handler) check() error {
	if _, known := pb.AssetOperation_name[int32(h.Operation)]; !known ||
		h.Operation == pb.AssetOperation_ASSET_OPERATION_UNSPECIFIED {
		return fmt.Errorf("tx: handler for unknown operation %d", h.Operation)
	}
	switch {
	case !h.Scope.Valid():
		return fmt.Errorf("tx: %s: scope %q", h.Operation, h.Scope)
	case h.Locks == nil || h.Run == nil:
		return fmt.Errorf("tx: %s: Locks and Run are required", h.Operation)
	case len(h.Events) == 0 && !h.NoEvents:
		return fmt.Errorf("tx: %s: no domain events declared", h.Operation)
	case h.MergeSubKeys != nil && !h.PerSubKey:
		return fmt.Errorf("tx: %s: MergeSubKeys on a command without sub keys", h.Operation)
	case len(h.Events) > 0 && h.NoEvents:
		return fmt.Errorf("tx: %s: events declared on a NoEvents command", h.Operation)
	}
	for _, c := range h.Codes {
		if _, known := pb.ErrorCode_name[int32(c)]; !known || c == pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
			return fmt.Errorf("tx: %s: error code %d", h.Operation, c)
		}
	}
	return nil
}

// Lookup returns the handler of an operation.
func (r *Registry) Lookup(op pb.AssetOperation) (Handler, bool) {
	h, ok := r.byOp[op]
	return h, ok
}

// Declarations returns every handler in operation order (§19 listing).
func (r *Registry) Declarations() []Handler {
	out := make([]Handler, 0, len(r.byOp))
	for _, h := range r.byOp {
		out = append(out, h)
	}
	slices.SortFunc(out, func(a, b Handler) int { return int(a.Operation) - int(b.Operation) })
	return out
}

// Work is what a handler sees of its command's transaction.
type Work struct {
	Cmd         Command
	Tx          Querier
	Now         time.Time
	RootEventID string // the command's own root event
	ConfigHash  string // the configuration the transaction runs on
	IDs         id.Generator

	events   []telemetry.Event
	refusals []telemetry.Event
	// testMarked test-marks every event of the command (MarkTest).
	testMarked bool
	after      []func()
	lookup     func(ctx context.Context, k Key) (Record, bool, error)
}

// ResultOf reads the stored result of another request (ISS-284: whether a
// refunded use has finished), committed results only; found is false
// while that request has none (not arrived, still running, or retryable).
func (w *Work) ResultOf(ctx context.Context, k Key) (Record, bool, error) {
	if w.lookup == nil {
		return Record{}, false, fmt.Errorf("%w: no result lookup", ErrInvariant)
	}
	return w.lookup(ctx, k)
}

// MarkTest test-marks every event the command emits (telemetry
// TestMarked). A handler that only runs for test accounts calls it once it
// checked the account (P2-D09 GM quest jumps run the shared quest paths;
// 总指挥 2026-12-30).
func (w *Work) MarkTest() { w.testMarked = true }

// Emit queues a domain event; the executor emits it after the commit,
// filled with the request ID, root event and server tick, never before.
func (w *Work) Emit(ev telemetry.Event) { w.events = append(w.events, ev) }

// EmitOnRefusal queues an event of the handler's refusal (REJECTED or
// FAILED_FINAL; ISS-277② asset.refund.failed): the business transaction is
// rolled back, and after the refusal result is stored the executor fills
// the event like Emit's, writes it as a warning log line with its fields
// and emits it. A committed command and a replay never emit it.
func (w *Work) EmitOnRefusal(ev telemetry.Event) { w.refusals = append(w.refusals, ev) }

// AfterCommit queues fn to run after a successful commit (for example the
// wallet ledger's Announce).
func (w *Work) AfterCommit(fn func()) { w.after = append(w.after, fn) }

// Outcome is a handler's answer.
type Outcome struct {
	Status         Status // SUCCESS, REJECTED or FAILED_FINAL
	Code           pb.ErrorCode
	Views          *pb.AssetViewSync
	Grants         []*pb.RewardGrant
	BuybackEvicted uint32
	// Costs are what a successful command took: currency lines
	// (wallet.Ledger.Grants of its debits) and recalled items (P2-B11b,
	// AssetCommandResult.costs).
	Costs []*pb.RewardGrant
	// SellPreview is the fresh sale preview a SHOP_SELL refused with
	// BUYBACK_EVICT_UNCONFIRMED answers with (ISS-306③).
	SellPreview *pb.ShopSellPreview
	// QuestSlotFull is the quest kind and cap a QUEST_ACCEPT refused with
	// QUEST_SLOT_FULL answers with (ISS-325②). Like every result field it
	// is in the stored result, so a resend replays it.
	QuestSlotFull *pb.QuestSlotFull
	// LoadoutRejected is the bar rule a SKILL_LOADOUT_SET refused with
	// (P2-A09b); stored and replayed like QuestSlotFull.
	LoadoutRejected *pb.LoadoutRejected
	// LoadoutRemoved are the skills a successful MANUAL_SWITCH took off the
	// bar, in slot order (ISS-351); stored and replayed like QuestSlotFull.
	LoadoutRemoved []string
	// WalletEntries are the ledger rows a successful command wrote
	// (wallet.EntryViews, P2-C12b): result() puts them in
	// views.wallet_entries, one per row in ledger order; stored and
	// replayed with the result.
	WalletEntries []*pb.WalletEntryView
}

// Success is a committed outcome with the views it changed.
func Success(views *pb.AssetViewSync, grants ...*pb.RewardGrant) Outcome {
	return Outcome{Status: StatusSuccess, Views: views, Grants: grants}
}

// Reject is a business refusal: nothing changes.
func Reject(code pb.ErrorCode) Outcome { return Outcome{Status: StatusRejected, Code: code} }

// FailFinal is a failure that retrying cannot fix: nothing changes.
func FailFinal(code pb.ErrorCode) Outcome { return Outcome{Status: StatusFinal, Code: code} }
