package world

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// 归营符 refunds (ISS-275①). A talisman's ITEM_USE commits before its
// position transaction; when that transaction is refused, or its outcome
// stays unknown after the resends (the player is not moved), the world
// gives one talisman back through the B line's refund, on the recall's
// own goroutine, never on a map loop. The refund's request ID is derived
// from the use's by the B line, so a resend is the same request: an
// unknown outcome is resent like a position transaction (the same
// asset_tx.unknown_query_attempts_count and unknown_query_backoff_ms),
// each send bounded by the asset commit timeout. The outcome is handed to
// the map's loop (scene.TalismanRefunded: the bag view is reloaded; a refund the full
// bag could not take went to the reward stash, 总指挥 2026-12-30, and its
// result is pushed to the player with the bag and stash views reloaded).

// ISS-275① 补充: the loop also hands out the talismans spent without a
// landing (DEATH, LEFT_MAP, CAMP_UNAVAILABLE; scene.TalismanRefund) and
// the world refunds them the same way, the reason passed to the B line.
// A character who left the map is refunded all the same (into its bag);
// its loop then only finds nobody to tell.

// ISS-284: a refund that reaches the kernel before its use committed is
// FAILED_RETRYABLE and resent like an unknown one; a use that consumed
// nothing ends it as not needed (REJECTED ASSET_NOT_FOUND, logged); no
// conclusion after the resends is audited (asset.refund.failed UNRESOLVED).

// refundTalisman refunds the talisman of q and hands the outcome to in's
// loop. Without a refunder it only logs the miss.
func (s *Service) refundTalisman(in *instance, q scene.TalismanRefund) {
	ctx := context.Background()
	attrs := []slog.Attr{slog.Int64("character_id", int64(q.Character)), slog.String("use_request_id", q.UseRequestID),
		slog.String("reason", q.Reason.String())}
	if s.deps.Refunds == nil {
		s.deps.Log.Warn(ctx, "talisman not refunded: no refunder wired", attrs...)
		return
	}
	res, err := s.refundSettle(ctx, q)
	code := refundCode(res, err)
	switch {
	case code == 0 && scene.RefundStashed(res): // 总指挥 2026-12-30: bag full, to pending claims
		s.deps.Log.Info(ctx, "talisman refunded into the reward stash: bag full", attrs...)
	case code == 0:
		s.deps.Log.Info(ctx, "talisman refunded", attrs...)
	case code == pb.ErrorCode_ERROR_CODE_BAG_FULL: // no stash wired; the kernel emitted asset.refund.failed
		s.deps.Log.Warn(ctx, "talisman refund refused: bag full", attrs...)
	case code == pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND: // ISS-284 c): the use consumed nothing
		s.deps.Log.Info(ctx, "talisman refund not needed: the use consumed nothing", attrs...)
	case refundUnknown(res, err):
		s.deps.Log.Error(ctx, "talisman refund unresolved after the resends; audited",
			append(attrs, slog.String("result", res.GetResult().String()), slog.Any("error", err))...)
		s.auditUnresolvedRefund(ctx, q)
	default:
		s.deps.Log.Error(ctx, "talisman refund failed", append(attrs, slog.String("code", code.String()),
			slog.Any("error", err))...)
	}
	if err := in.z.Exec(func(t zone.Tick) { in.sc.TalismanRefunded(t, q.Character, code, res) }); err != nil {
		s.noticeLost(ctx, "talisman refund outcome not queued", err, attrs...)
	}
}

// refundSettle sends the refund, resending while its outcome is unknown.
func (s *Service) refundSettle(ctx context.Context, q scene.TalismanRefund) (*pb.AssetCommandResult, error) {
	rt := s.deps.Runtime
	for sent := 0; ; sent++ {
		res, err := s.refundOnce(ctx, q)
		if !refundUnknown(res, err) || sent >= rt.relocRetries {
			return res, err
		}
		s.deps.Log.Warn(ctx, "talisman refund outcome unknown; resending", slog.Int64("character_id", int64(q.Character)),
			slog.String("use_request_id", q.UseRequestID), slog.Int("resend", sent+1), slog.Any("error", err))
		if perr := s.pause(ctx, rt.relocBackoff); perr != nil {
			return res, err
		}
	}
}

// refundOnce sends the refund once, bounded by the commit timeout.
func (s *Service) refundOnce(ctx context.Context, q scene.TalismanRefund) (*pb.AssetCommandResult, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(s.deps.Runtime.handoffWait)*time.Millisecond)
	defer cancel()
	return s.deps.Refunds.RefundTalisman(ctx, q.Character, q.UseRequestID, q.Reason)
}

// refundUnknown reports a refund without a conclusion yet, resent with the
// same request: an error that is not a refusal, no result, an UNKNOWN
// result (it may have committed), or FAILED_RETRYABLE (nothing committed;
// ISS-284: the use may not have committed yet).
func refundUnknown(res *pb.AssetCommandResult, err error) bool {
	if err != nil {
		var pe *port.Error
		return !errors.As(err, &pe)
	}
	return res == nil || res.GetResult() == pb.AssetResult_ASSET_RESULT_UNKNOWN ||
		res.GetResult() == pb.AssetResult_ASSET_RESULT_FAILED_RETRYABLE
}

// Audit of a refund still without a conclusion after the resends (ISS-284
// d): asset.refund.failed with failure UNRESOLVED goes to reconciliation.
// The template is not known here (the use may never have committed).
const (
	eventRefundFailed        = "asset.refund.failed"
	refundFailureUnresolved  = "UNRESOLVED"
	refundReasonPrefix       = "REFUND_REASON_"
	refundCompensationPrefix = "compensation:"
)

// The test mark is the account's, read by character ID: the character has
// usually left the world by now (ISS-285).
func (s *Service) auditUnresolvedRefund(ctx context.Context, q scene.TalismanRefund) {
	_ = s.deps.Telemetry.Emit(telemetry.Event{Name: eventRefundFailed, Class: telemetry.ClassAudit,
		OccurredUnixMs: s.deps.Clock.Now().UnixMilli(), Character: int64(q.Character),
		TestMarked: s.testCharacter(ctx, q.Character), RootEventID: refundCompensationPrefix + q.UseRequestID,
		Fields: []telemetry.Field{telemetry.Int("character_id", int64(q.Character)),
			telemetry.String("use_request_id", q.UseRequestID),
			telemetry.String("reason", strings.TrimPrefix(q.Reason.String(), refundReasonPrefix)),
			telemetry.String("failure", refundFailureUnresolved)}})
}

// refundCode is the refund's outcome: zero when refunded, WORLD_BUSY when
// it stayed unknown, else the refusal's code (INTERNAL when it has none).
func refundCode(res *pb.AssetCommandResult, err error) pb.ErrorCode {
	switch {
	case refundUnknown(res, err):
		return pb.ErrorCode_ERROR_CODE_WORLD_BUSY
	case err != nil:
		return port.CodeOf(err)
	case res.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS:
		return 0
	case res.GetErrorCode() != 0:
		return res.GetErrorCode()
	}
	return pb.ErrorCode_ERROR_CODE_INTERNAL
}
