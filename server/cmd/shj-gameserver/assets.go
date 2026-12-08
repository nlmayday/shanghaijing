package main

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/persist/requestdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// assetKernel is the asset command executor and its expired-result
// clean-up (P2-B03, P2-B04), on the PostgreSQL result tables. Command
// handlers are registered by their tasks (P2-B05 onward); until then every
// command is FAILED_FINAL NOT_IMPLEMENTED, and queries and views work.
type assetKernel struct {
	params   tx.Params
	store    *requestdb.Store
	registry *tx.Registry
	exec     *tx.Executor
	cleaner  *tx.Cleaner
}

func newAssetKernel(p *prepared, pool *pgxpool.Pool, clk clock.Clock, ids id.Generator, events telemetry.Emitter,
	logger log.Logger) (*assetKernel, error) {
	k := &assetKernel{params: p.assetTx, store: requestdb.New(pool), registry: tx.NewRegistry()}
	sl := slog.New(bridgeHandler{log: logger})
	hash := p.configHash
	var err error
	if k.exec, err = tx.NewExecutor(tx.Deps{Store: k.store, Registry: k.registry, Clock: clk, IDs: ids,
		ConfigHash: func() string { return hash }, Events: events, Log: sl, Config: p.assetTx.Config}); err != nil {
		return nil, err
	}
	if k.cleaner, err = tx.NewCleaner(k.store, clk, p.assetTx.CleanupBatch, p.assetTx.CleanupInterval, sl); err != nil {
		return nil, err
	}
	return k, nil
}

// bridgeHandler lets packages that log through *slog.Logger (asset/tx)
// write to the process logger, which redacts and adds context attributes.
type bridgeHandler struct {
	log   log.Logger
	attrs []slog.Attr
}

func (h bridgeHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h bridgeHandler) Handle(ctx context.Context, r slog.Record) error {
	attrs := make([]slog.Attr, 0, len(h.attrs)+r.NumAttrs())
	attrs = append(attrs, h.attrs...)
	r.Attrs(func(a slog.Attr) bool {
		attrs = append(attrs, a)
		return true
	})
	switch {
	case r.Level >= slog.LevelError:
		h.log.Error(ctx, r.Message, attrs...)
	case r.Level >= slog.LevelWarn:
		h.log.Warn(ctx, r.Message, attrs...)
	case r.Level >= slog.LevelInfo:
		h.log.Info(ctx, r.Message, attrs...)
	default:
		h.log.Debug(ctx, r.Message, attrs...)
	}
	return nil
}

func (h bridgeHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return bridgeHandler{log: h.log, attrs: append(append([]slog.Attr{}, h.attrs...), attrs...)}
}

// WithGroup is not used by the bridged packages; groups are flattened.
func (h bridgeHandler) WithGroup(string) slog.Handler { return h }
