package world

import (
	"context"
	"log/slog"
)

// Outcomes the loops' task queues refuse (ISS-394). Work done outside a
// map loop hands its outcome back with zone.Exec, which never blocks and
// refuses when the task queue is full. Nothing retries the hand-back:
//   - an outcome of asset or drop work (kill settlement, pickup, expiry,
//     live drop load or placement) is counted in AssetOutcomesLost; the
//     loop itself hands the same work out again with the same idempotency
//     key after asset_tx.loop_outcome_timeout_ms (loot.Book, ground.Table,
//     scene outcome_wait.go), so no plan or drop is stranded;
//   - a presentation notice (an answer, a reload, a view refresh) changes
//     no facts; it is counted in NoticesLost and dropped.

// outcomeLost logs and counts a refused asset or drop outcome.
func (s *Service) outcomeLost(ctx context.Context, msg string, err error, attrs ...slog.Attr) {
	s.outcomesLost.Add(1)
	s.deps.Log.Warn(ctx, msg, append(attrs, slog.String("error", err.Error()))...)
}

// noticeLost logs and counts a refused presentation notice.
func (s *Service) noticeLost(ctx context.Context, msg string, err error, attrs ...slog.Attr) {
	s.noticesLost.Add(1)
	s.deps.Log.Warn(ctx, msg, append(attrs, slog.String("error", err.Error()))...)
}
