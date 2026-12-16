package main

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nlmayday/shanghaijing/server/internal/domain/inventory"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/assetview"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
)

// baseShareTimeout bounds the base-share read of one view's decoration (a
// display field: on timeout the view goes without display stats).
const baseShareTimeout = 2 * time.Second

// baseShareReader reads equipment base shares by item ID
// (assetview.BaseShares).
type baseShareReader func(ctx context.Context, ids []int64) (map[int64]int64, error)

// poolBaseShares reads base shares over pool.
func poolBaseShares(pool *pgxpool.Pool) baseShareReader {
	return func(ctx context.Context, ids []int64) (map[int64]int64, error) {
		return assetview.BaseShares(ctx, pool, ids)
	}
}

// displayStats fills v's equipment display stats (inventory.Catalog,
// computed by rules/item from the generation input and the base share read
// here; base_share itself is never sent). Failures are logged and leave the
// view without display stats; the view is never refused for them.
func displayStats(c inventory.Catalog, logger log.Logger, shares baseShareReader, v *pb.AssetViewSync) {
	var ids []int64
	for _, it := range v.GetItems() {
		if it.GetQualityId() == "" {
			continue
		}
		if id, err := strconv.ParseInt(it.GetInstanceId(), 10, 64); err == nil {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 || shares == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), baseShareTimeout)
	defer cancel()
	read, err := shares(ctx, ids)
	if err != nil {
		logger.Warn(ctx, "asset view: base shares not read; no display stats", slog.String("err", err.Error()))
		return
	}
	byID := make(map[string]int64, len(read))
	for id, s := range read {
		byID[strconv.FormatInt(id, 10)] = s
	}
	if err := c.FillDisplayStats(v, byID); err != nil {
		logger.Warn(ctx, "asset view: display stats not computed", slog.String("err", err.Error()))
	}
}
