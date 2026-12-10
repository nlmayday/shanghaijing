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

// listTeleports reads the destination list of request q through the B
// line (P2-B12 他方请求②) on its own goroutine, bounded by the asset
// commit timeout, and hands the answer to in's loop (scene.TeleportListed:
// the world state reasons are overlaid there). A definite failure
// (*port.Error) answers its code; any other error is a dependency failure,
// UNAVAILABLE. The list is read only, so nothing is resent.
func (s *Service) listTeleports(in *instance, q scene.TeleportListRequest) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(s.deps.Runtime.handoffWait)*time.Millisecond)
	defer cancel()
	list, err := s.deps.Teleports.TeleportDestinations(ctx, q.Character, q.ServiceID)
	var code pb.ErrorCode
	if err != nil {
		code = listCode(err)
		s.deps.Log.Warn(ctx, "teleport destinations not listed", slog.Int64("character_id", int64(q.Character)),
			slog.String("service_id", q.ServiceID), slog.String("request_id", q.RequestID), slog.String("error", err.Error()))
	}
	view := &pb.TeleportDestinationsView{Destinations: list, ConfigHash: s.deps.Runtime.bundle.Combat.Params.ConfigHash}
	if err := in.z.Exec(func(t zone.Tick) { in.sc.TeleportListed(t, q, view, code) }); err != nil {
		s.deps.Log.Warn(ctx, "teleport destinations not queued", slog.Int64("character_id", int64(q.Character)),
			slog.String("error", err.Error()))
	}
}

// listCode is a failed list's code: a refusal's own, UNAVAILABLE otherwise.
func listCode(err error) pb.ErrorCode {
	var pe *port.Error
	if errors.As(err, &pe) {
		return port.CodeOf(err)
	}
	return pb.ErrorCode_ERROR_CODE_UNAVAILABLE
}
