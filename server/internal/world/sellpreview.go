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

// previewSale reads the sell preview of request q through the B line
// (P2-B11 他方请求) on its own goroutine, bounded by the asset commit
// timeout, and hands the answer to in's loop (scene.SellPreviewed). A
// definite failure (*port.Error) answers its code; any other error is a
// dependency failure, UNAVAILABLE. The preview is read only, so nothing is
// resent.
func (s *Service) previewSale(in *instance, previews port.SellPreviewer, q scene.SellPreviewRequest) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(s.deps.Runtime.handoffWait)*time.Millisecond)
	defer cancel()
	preview, err := previews.SellPreview(ctx, q.Character, q.Items)
	var code pb.ErrorCode
	if err != nil {
		code = listCode(err)
		s.deps.Log.Warn(ctx, "sell preview not built", slog.Int64("character_id", int64(q.Character)),
			slog.String("request_id", q.RequestID), slog.String("error", err.Error()))
	}
	if err := in.z.Exec(func(t zone.Tick) { in.sc.SellPreviewed(t, q, preview, code) }); err != nil {
		s.deps.Log.Warn(ctx, "sell preview not queued", slog.Int64("character_id", int64(q.Character)),
			slog.String("error", err.Error()))
	}
}
