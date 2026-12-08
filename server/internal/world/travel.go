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
// not committed separately (the world state save keeps it).
func (s *Service) recallCommit(in *instance, q scene.RecallRequest) {
	var code pb.ErrorCode
	if s.deps.Relocator != nil {
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(s.deps.Runtime.handoffWait)*time.Millisecond)
		_, err := s.deps.Relocator.Relocate(ctx, port.Relocation{Character: q.Character,
			RequestID: fmt.Sprintf("recall:%s:%d:%d", in.id, q.Character, q.Channel),
			Reason:    pb.MapTransferReason_MAP_TRANSFER_REASON_RECALL, From: in.mapID, To: in.mapID,
			PosXMM: int32(q.Landing.X), PosYMM: int32(q.Landing.Y)})
		cancel()
		if err != nil {
			code = port.CodeOf(err)
			s.deps.Log.Warn(context.Background(), "recall position not committed", slog.Int64("character_id", int64(q.Character)),
				slog.String("error", err.Error()))
		}
	}
	if err := in.z.Exec(func(t zone.Tick) { in.sc.RecallCommitted(t, q, code) }); err != nil {
		s.deps.Log.Warn(context.Background(), "recall landing not queued", slog.Int64("character_id", int64(q.Character)),
			slog.String("error", err.Error()))
	}
}

// activate commits a waystone activation (P2-B12). The request ID is the
// character and the waystone, so a repeat is the same request. A failure
// is logged and forgotten on the loop: walking in again retries.
func (s *Service) activate(in *instance, d scene.DiscoverRequest) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(s.deps.Runtime.handoffWait)*time.Millisecond)
	defer cancel()
	res, err := s.deps.Waystones.ActivateWaystone(ctx, port.WaystoneActivation{Character: d.Character,
		RequestID: fmt.Sprintf("waystone:%d:%s", d.Character, d.Waystone), LandmarkID: d.Waystone, Map: in.mapID})
	if err == nil {
		s.deps.Log.Info(ctx, "waystone activated", slog.Int64("character_id", int64(d.Character)),
			slog.String("landmark_id", d.Waystone), slog.Bool("first", res.FirstActivation))
		return
	}
	s.deps.Log.Warn(ctx, "waystone activation failed", slog.Int64("character_id", int64(d.Character)),
		slog.String("landmark_id", d.Waystone), slog.String("error", err.Error()))
	if err := in.z.Exec(func(t zone.Tick) { in.sc.WaystoneFailed(t, d.Character, d.Waystone) }); err != nil {
		s.deps.Log.Warn(ctx, "waystone failure not queued", slog.Int64("character_id", int64(d.Character)),
			slog.String("error", err.Error()))
	}
}
