package world

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/loot"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Ground drop transactions outside the loops (P2-A13; world/loot/
// CONTRACT.md §5, §7). A map loop hands out a prechecked pickup or a due
// expiry; the world calls the B line's GroundLoot on its own goroutine,
// resends an unknown outcome with the same idempotency key like a kill
// settlement (asset_tx.unknown_query_attempts_count and _backoff_ms, each
// call bounded by the asset commit timeout) and hands the outcome back to
// the loop. A starting loop loads its live drops (LiveDrops).

// Configuration the ground drops read directly (LOOT-GROUND-V1, which has
// its own parameter set schema; ISS-286, ISS-287).
const (
	groundSet        = "LOOT-GROUND-V1"
	pickupRangeParam = "param:" + groundSet + "/ground.pickup_range_m"
	warningLeadParam = "param:" + groundSet + "/ground.high_value_warning_lead_ms"
)

// bindGround binds the ground drop rules of a runtime with kill
// settlement; a missing value fails the assembly.
func (r *Runtime) bindGround(src bind.Source, _ Options) error {
	if r.loot == nil {
		return nil
	}
	res := bind.Resolver{Src: src}
	rng, err := res.Metres(pickupRangeParam)
	if err != nil {
		return fmt.Errorf("ground drops: %w", err)
	}
	lead, err := res.Millis(warningLeadParam)
	if err != nil {
		return fmt.Errorf("ground drops: %w", err)
	}
	if rng <= 0 || lead <= 0 {
		return fmt.Errorf("ground drops: pickup range %d mm, warning lead %d ms", rng, lead)
	}
	rules := *r.loot
	r.ground = &scene.GroundRules{PickupRange: rng, WarningLead: lead, RetryMs: int64(r.relocBackoff),
		Kind: rules.DropKind, Names: rules.Names, Icons: rules.Icons}
	return nil
}

func (s *Service) groundLoot() port.GroundLoot {
	if s.deps.Ground == nil {
		return loot.Unavailable{} // until P2-B06 is wired
	}
	return s.deps.Ground
}

// pickup commits the drops of q and hands the outcomes to in's loop.
func (s *Service) pickup(in *instance, q scene.PickupRequest) {
	outs := s.pickupAll(context.Background(), q)
	if err := in.z.Exec(func(t zone.Tick) { in.sc.PickupDone(t, q, outs) }); err != nil {
		s.deps.Log.Warn(context.Background(), "pickup outcome not queued", slog.String("request_id", q.RequestID),
			slog.String("error", err.Error()))
	}
}

// pickupAll commits each drop of q in order, each its own transaction.
func (s *Service) pickupAll(ctx context.Context, q scene.PickupRequest) []scene.PickupOutcome {
	reqs := q.Requests()
	outs := make([]scene.PickupOutcome, len(reqs))
	for i, r := range reqs {
		res, err := resend(s, ctx, func(ctx context.Context) (*pb.AssetCommandResult, error) {
			return s.groundLoot().Pickup(ctx, r)
		})
		if err == nil && res == nil {
			err = fmt.Errorf("pickup of drop %d: no result", r.DropID)
		}
		outs[i] = scene.PickupOutcome{DropID: r.DropID, Result: res, Err: err}
	}
	return outs
}

// expireDrop destroys a drop whose ground expiry in's loop reached and
// hands the outcome back.
func (s *Service) expireDrop(in *instance, q lootplan.ExpireRequest) {
	res, err := resend(s, context.Background(), func(ctx context.Context) (lootplan.ExpireResult, error) {
		return s.groundLoot().Expire(ctx, q)
	})
	if xerr := in.z.Exec(func(t zone.Tick) { in.sc.DropExpired(t, q.DropID, res, err) }); xerr != nil {
		s.deps.Log.Warn(context.Background(), "drop expiry outcome not queued", slog.Int64("drop_id", q.DropID),
			slog.String("error", xerr.Error()))
	}
}

// restoreDrops loads in's live drops and puts them back on its loop
// (CONTRACT.md §5 循环重启). A failed load is logged; the drops stay in
// the database and come back on the next start.
func (s *Service) restoreDrops(in *instance) {
	ctx, cancel := s.commitCtx(context.Background())
	defer cancel()
	recs, err := s.groundLoot().LiveDrops(ctx, in.id)
	if err != nil {
		s.deps.Log.Error(ctx, "live ground drops not loaded", slog.String("map_instance", string(in.id)),
			slog.String("error", err.Error()))
		return
	}
	if len(recs) == 0 {
		return
	}
	recs = slices.Clone(recs)
	if err := in.z.Exec(func(t zone.Tick) { in.sc.RestoreDrops(t, recs) }); err != nil {
		s.deps.Log.Error(ctx, "live ground drops not queued", slog.String("map_instance", string(in.id)),
			slog.String("error", err.Error()))
	}
}

func (s *Service) commitCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, time.Duration(s.deps.Runtime.handoffWait)*time.Millisecond)
}

// resend calls fn, resending while its outcome is unknown (an error that
// is not a *port.Error), at most asset_tx.unknown_query_attempts_count
// times after the first, with the backoff between.
func resend[T any](s *Service, ctx context.Context, fn func(context.Context) (T, error)) (T, error) {
	rt := s.deps.Runtime
	for sent := 0; ; sent++ {
		cctx, cancel := s.commitCtx(ctx)
		v, err := fn(cctx)
		cancel()
		if !settleUnknown(err) || sent >= rt.relocRetries {
			return v, err
		}
		if perr := s.pause(ctx, rt.relocBackoff); perr != nil {
			return v, err
		}
	}
}
