package world

import (
	"context"
	"log/slog"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// viewShop reads the shop view of request q through the B line (P2-B10
// 他方请求②) on its own goroutine, bounded by the asset commit timeout, and
// hands the answer to in's loop (scene.ShopViewed). A definite failure
// (*port.Error) answers its code; any other error is a dependency failure,
// UNAVAILABLE. The view is read only, so nothing is resent.
func (s *Service) viewShop(in *instance, viewer port.ShopViewer, q scene.ShopViewRequest) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(s.deps.Runtime.handoffWait)*time.Millisecond)
	defer cancel()
	view, err := viewer.ShopView(ctx, q.Character, q.ShopID)
	var code pb.ErrorCode
	if err != nil {
		code = listCode(err)
		s.deps.Log.Warn(ctx, "shop view not built", slog.Int64("character_id", int64(q.Character)),
			slog.String("shop_id", q.ShopID), slog.String("request_id", q.RequestID), slog.String("error", err.Error()))
	}
	if err := in.z.Exec(func(t zone.Tick) { in.sc.ShopViewed(t, q, view, code) }); err != nil {
		s.deps.Log.Warn(ctx, "shop view not queued", slog.Int64("character_id", int64(q.Character)),
			slog.String("error", err.Error()))
	}
}
