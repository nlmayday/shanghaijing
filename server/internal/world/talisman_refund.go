package world

import (
	"context"
	"errors"
	"log/slog"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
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
// the map's loop (scene.TalismanRefunded: the bag view is reloaded; a full
// bag tells the player BAG_FULL, the kernel audits it).

// refundTalisman refunds the talisman of the failed landing q and hands
// the outcome to in's loop. Without a refunder it only logs the miss.
func (s *Service) refundTalisman(in *instance, q scene.RecallRequest) {
	ctx := context.Background()
	attrs := []slog.Attr{slog.Int64("character_id", int64(q.Character)), slog.String("use_request_id", q.UseRequestID)}
	if s.deps.Refunds == nil {
		s.deps.Log.Warn(ctx, "talisman not refunded: no refunder wired", attrs...)
		return
	}
	res, err := s.refundSettle(ctx, q.Character, q.UseRequestID)
	code := refundCode(res, err)
	switch {
	case code == 0:
		s.deps.Log.Info(ctx, "talisman refunded", attrs...)
	case code == pb.ErrorCode_ERROR_CODE_BAG_FULL: // the kernel emitted asset.refund.failed
		s.deps.Log.Warn(ctx, "talisman refund refused: bag full", attrs...)
	default:
		s.deps.Log.Error(ctx, "talisman refund failed", append(attrs, slog.String("code", code.String()),
			slog.Any("error", err))...)
	}
	if err := in.z.Exec(func(t zone.Tick) { in.sc.TalismanRefunded(t, q.Character, code) }); err != nil {
		s.deps.Log.Warn(ctx, "talisman refund outcome not queued", append(attrs, slog.String("error", err.Error()))...)
	}
}

// refundSettle sends the refund, resending while its outcome is unknown.
func (s *Service) refundSettle(ctx context.Context, c port.CharacterID, use string) (*pb.AssetCommandResult, error) {
	rt := s.deps.Runtime
	for sent := 0; ; sent++ {
		res, err := s.refundOnce(ctx, c, use)
		if !refundUnknown(res, err) || sent >= rt.relocRetries {
			return res, err
		}
		s.deps.Log.Warn(ctx, "talisman refund outcome unknown; resending", slog.Int64("character_id", int64(c)),
			slog.String("use_request_id", use), slog.Int("resend", sent+1), slog.Any("error", err))
		if perr := s.pause(ctx, rt.relocBackoff); perr != nil {
			return res, err
		}
	}
}

// refundOnce sends the refund once, bounded by the commit timeout.
func (s *Service) refundOnce(ctx context.Context, c port.CharacterID, use string) (*pb.AssetCommandResult, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(s.deps.Runtime.handoffWait)*time.Millisecond)
	defer cancel()
	return s.deps.Refunds.RefundTalisman(ctx, c, use)
}

// refundUnknown reports a refund that may have committed: an error that is
// not a refusal, no result, or an UNKNOWN result.
func refundUnknown(res *pb.AssetCommandResult, err error) bool {
	if err != nil {
		var pe *port.Error
		return !errors.As(err, &pe)
	}
	return res == nil || res.GetResult() == pb.AssetResult_ASSET_RESULT_UNKNOWN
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
