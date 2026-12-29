package world

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Recall landings and waystone activations (P2-A15), each run outside
// every loop on its own goroutine and ended on the map's loop.

// recallCommit commits a completed recall's landing through the position
// transaction (reason RECALL, the map to itself; P2-S04), bounded by the
// asset commit timeout, then lands the player on the loop, or tells it the
// refusal and leaves it where it is. Without a Relocator the landing is
// not committed separately (the world state save keeps it). A 归营符
// landing that failed (refused, or still unknown: the player is not
// moved) then refunds the talisman (ISS-275①, talisman_refund.go).
func (s *Service) recallCommit(in *instance, q scene.RecallRequest) {
	key := recallRunKey(in, q.Channel)
	s.runBegin(q.Character, key)
	ctx, cancel := s.handoffCtx(context.Background()) // the run's bound (handoff_bound.go)
	defer cancel()
	var code pb.ErrorCode
	if s.deps.Relocator != nil {
		_, err := s.settle(ctx, port.Relocation{Character: q.Character,
			RequestID: fmt.Sprintf("recall:%s:%d:%d", in.id, q.Character, q.Channel),
			Reason:    pb.MapTransferReason_MAP_TRANSFER_REASON_RECALL, From: in.mapID, To: in.mapID,
			PosXMM: int32(q.Landing.X), PosYMM: int32(q.Landing.Y)})
		if err != nil {
			code = relocCode(err)
			s.deps.Log.Warn(context.Background(), "recall position not committed", slog.Int64("character_id", int64(q.Character)),
				slog.String("error", err.Error()))
		}
	}
	end := func(t zone.Tick) { in.sc.RecallCommitted(t, q, code) }
	s.runEnd(q.Character, key, end) // handed again when the loop asks (ISS-395)
	if err := in.z.Exec(end); err != nil {
		s.outcomeLost(context.Background(), "recall landing not queued", err, slog.Int64("character_id", int64(q.Character)))
	}
	if code != 0 && q.UseRequestID != "" {
		s.refundTalisman(in, scene.TalismanRefund{Character: q.Character, UseRequestID: q.UseRequestID,
			Reason: pb.RefundReason_REFUND_REASON_RELOCATE_FAILED})
	}
}

// activate commits a waystone activation (P2-B12), or an ordinary
// landmark's discovery (d.Plain, P2-S07e: same table, no teleport). The
// request ID is the character and the landmark, so a repeat is the same
// request. A failure is logged and forgotten on the loop: walking in again
// retries.
func (s *Service) activate(in *instance, d scene.DiscoverRequest) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(s.deps.Runtime.handoffWait)*time.Millisecond)
	defer cancel()
	kind := "waystone"
	if d.Plain {
		kind = "landmark"
	}
	req := d.RequestID()
	res, err := s.deps.Waystones.ActivateWaystone(ctx, port.WaystoneActivation{Character: d.Character,
		RequestID: req, LandmarkID: d.Waystone, Map: in.mapID, Plain: d.Plain})
	if err == nil {
		s.deps.Log.Info(ctx, kind+" discovered", slog.Int64("character_id", int64(d.Character)),
			slog.String("landmark_id", d.Waystone), slog.Bool("first", res.FirstActivation))
		// The discovery's root event is its request ID (landmark_discoveries).
		s.recordQuest(ctx, port.QuestEvent{Character: d.Character, Kind: port.QuestVisitLandmark, Ref: d.Waystone,
			MapID: string(in.mapID), RootEventID: req})
		s.waystoneCommitted(ctx, in, d)
		return
	}
	s.deps.Log.Warn(ctx, "waystone activation failed", slog.Int64("character_id", int64(d.Character)),
		slog.String("landmark_id", d.Waystone), slog.String("error", err.Error()))
	if err := in.z.Exec(func(t zone.Tick) { in.sc.WaystoneFailed(t, d.Character, d.Waystone) }); err != nil {
		s.noticeLost(ctx, "waystone failure not queued", err, slog.Int64("character_id", int64(d.Character)))
	}
}

// waystoneCommitted tells the loop a camp waystone's activation committed
// (P2-S07h: the waystone entity and the map view); a plain landmark's
// discovery changes neither.
func (s *Service) waystoneCommitted(ctx context.Context, in *instance, d scene.DiscoverRequest) {
	if d.Plain {
		return
	}
	if err := in.z.Exec(func(t zone.Tick) { in.sc.WaystoneActivated(t, d.Character, d.Waystone) }); err != nil {
		s.noticeLost(ctx, "waystone activation not queued", err, slog.Int64("character_id", int64(d.Character)), slog.String("landmark_id", d.Waystone))
	}
}
