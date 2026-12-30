package tx

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// result builds the protocol result. Every result except UNKNOWN ends the
// command, so it lists the request_id in views.pending_cleared and the
// client drops the pending mark, with or without other views (ISS-244);
// UNKNOWN keeps the mark until a query settles it (§1.1 failure 2).
func (e *Executor) result(cmd Command, out Outcome, root string, at time.Time) *pb.AssetCommandResult {
	r := &pb.AssetCommandResult{RequestId: cmd.RequestID, Operation: cmd.Operation, Result: out.Status.Proto(),
		ErrorCode: out.Code, Grants: out.Grants, BuybackEvicted: out.BuybackEvicted, SellPreview: out.SellPreview,
		QuestSlotFull: out.QuestSlotFull, LoadoutRejected: out.LoadoutRejected}
	if out.Status == StatusSuccess {
		r.Costs = out.Costs // what a command took is only a success's (P2-B11b)
		r.LoadoutRemovedSkillIds = out.LoadoutRemoved
	}
	if out.Views != nil {
		r.Views = proto.Clone(out.Views).(*pb.AssetViewSync)
	}
	for _, k := range cmd.SubKeyOrder {
		// The request's layout for a query by request_id (ISS-409); the
		// pickup answer replaces it with its own entry (loot.withPickup).
		r.Pickups = append(r.Pickups, &pb.PickupItemResult{DropId: k})
	}
	if out.Status == StatusSuccess && len(out.WalletEntries) > 0 {
		if r.Views == nil {
			r.Views = &pb.AssetViewSync{}
		}
		for _, e := range out.WalletEntries {
			r.Views.WalletEntries = append(r.Views.WalletEntries, proto.Clone(e).(*pb.WalletEntryView))
		}
	}
	if out.Status == StatusSuccess {
		r.ErrorCode, r.CommittedAtUnixMs, r.RootEventId = pb.ErrorCode_ERROR_CODE_UNSPECIFIED, at.UnixMilli(), root
	}
	if out.Status != StatusUnknown {
		if r.Views == nil {
			r.Views = &pb.AssetViewSync{}
		}
		r.Views.PendingCleared = append(r.Views.PendingCleared, cmd.RequestID)
	}
	return r
}

// record is the stored row of a final result.
func (e *Executor) record(cmd Command, res *pb.AssetCommandResult, cfg string, now time.Time) (Record, error) {
	b, err := proto.MarshalOptions{Deterministic: true}.Marshal(res)
	if err != nil {
		return Record{}, fmt.Errorf("tx: marshal result: %w", err)
	}
	accepted := cmd.SubmittedAt
	if accepted.IsZero() {
		accepted = now
	}
	rec := Record{Key: cmd.Key, Operation: OperationName(cmd.Operation), RequestHash: cmd.RequestHash,
		Status: statusOf(res.GetResult()), Result: b, RootEventID: res.GetRootEventId(), ConfigHash: cfg,
		AcceptedAt: accepted, CommittedAt: now, RetainUntil: now.Add(e.d.Config.ResultRetention)}
	if rec.Status != StatusSuccess {
		rec.ErrorCode = CodeName(res.GetErrorCode())
	}
	return rec, nil
}

// OperationName is the stored name of an operation (asset_requests.operation).
func OperationName(op pb.AssetOperation) string {
	return strings.TrimPrefix(op.String(), "ASSET_OPERATION_")
}

// CodeName is the stored name of an error code (asset_requests.error_code).
func CodeName(c pb.ErrorCode) string { return strings.TrimPrefix(c.String(), "ERROR_CODE_") }

func statusOf(r pb.AssetResult) Status {
	for s, p := range statusProto {
		if p == r {
			return s
		}
	}
	return ""
}

// logResult writes one structured line per command (NFR-OBS-006): request
// ID, root event, configuration hash and server tick, never secrets.
func (e *Executor) logResult(ctx context.Context, cmd Command, res *pb.AssetCommandResult, cfg string, cause error, replayed bool) {
	status := statusOf(res.GetResult())
	attrs := []slog.Attr{slog.String("request_id", cmd.RequestID), slog.String("operation", OperationName(cmd.Operation)),
		slog.String("scope", string(cmd.Scope)), slog.Int64("actor", cmd.Actor), slog.Int64("account", cmd.Account),
		slog.String("status", string(status)), slog.String("root_event_id", res.GetRootEventId()),
		slog.String("config_hash", cfg), slog.Uint64("tick", cmd.Tick), slog.Bool("replayed", replayed)}
	if cmd.SubKey != "" {
		attrs = append(attrs, slog.String("sub_key", cmd.SubKey))
	}
	if c := res.GetErrorCode(); c != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		attrs = append(attrs, slog.String("error_code", CodeName(c)))
	}
	if cause != nil {
		attrs = append(attrs, slog.String("error", cause.Error()))
	}
	level := slog.LevelInfo
	switch {
	case status == StatusUnknown || res.GetErrorCode() == pb.ErrorCode_ERROR_CODE_INTERNAL ||
		res.GetErrorCode() == pb.ErrorCode_ERROR_CODE_ASSET_INVARIANT_FROZEN:
		level = slog.LevelError
	case status != StatusSuccess:
		level = slog.LevelWarn
	}
	e.d.Log.LogAttrs(ctx, level, "asset command", attrs...)
}

// announce emits the handler's events and runs its after-commit hooks,
// only after the commit succeeded.
func (e *Executor) announce(ctx context.Context, w *Work) {
	for _, ev := range w.events {
		e.emit(ctx, w, fill(w, ev))
	}
	for _, fn := range w.after {
		fn()
	}
}

// announceRefusal writes each of the handler's refusal events as a
// warning log line carrying its fields and emits it, after the refusal
// result was stored (Work.EmitOnRefusal).
func (e *Executor) announceRefusal(ctx context.Context, w *Work) {
	for _, ev := range w.refusals {
		ev = fill(w, ev)
		attrs := []slog.Attr{slog.String("event", ev.Name), slog.String("request_id", ev.RequestID),
			slog.Int64("actor", w.Cmd.Actor), slog.Int64("account", ev.Account),
			slog.String("root_event_id", ev.RootEventID)}
		for _, f := range ev.Fields {
			attrs = append(attrs, fieldAttr(f))
		}
		e.d.Log.LogAttrs(ctx, slog.LevelWarn, "asset refusal", attrs...)
		e.emit(ctx, w, ev)
	}
}

func (e *Executor) emit(ctx context.Context, w *Work, ev telemetry.Event) {
	if err := e.d.Events.Emit(ev); err != nil {
		e.d.Log.WarnContext(ctx, "telemetry: event refused", slog.String("event", ev.Name),
			slog.String("request_id", w.Cmd.RequestID), slog.String("error", err.Error()))
	}
}

// fill completes an event with the command's request ID, root event,
// server tick, clock reading, character and account where it has none.
func fill(w *Work, ev telemetry.Event) telemetry.Event {
	if ev.RequestID == "" {
		ev.RequestID = w.Cmd.RequestID
	}
	if ev.RootEventID == "" {
		ev.RootEventID = w.RootEventID
	}
	if ev.ServerTick == 0 {
		ev.ServerTick = w.Cmd.Tick
	}
	if ev.OccurredUnixMs == 0 {
		ev.OccurredUnixMs = w.Now.UnixMilli()
	}
	if ev.Character == 0 && w.Cmd.Scope == ScopeCharacter {
		ev.Character = w.Cmd.Actor
	}
	if ev.Account == 0 {
		ev.Account = w.Cmd.Account
	}
	if w.testMarked {
		ev.TestMarked = true
	}
	return ev
}

// fieldAttr is a telemetry field as a log attribute.
func fieldAttr(f telemetry.Field) slog.Attr {
	switch f.Kind {
	case telemetry.KindInt:
		return slog.Int64(f.Key, f.Int)
	case telemetry.KindBool:
		return slog.Bool(f.Key, f.Bool)
	case telemetry.KindFloat:
		return slog.Float64(f.Key, f.Num)
	}
	return slog.String(f.Key, f.Str)
}
