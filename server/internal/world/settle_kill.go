package world

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/world/loot"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Kill settlement submission (P2-A12a; world/loot/CONTRACT.md §7). A map
// loop plans a monster death and hands the plan out; the world commits it
// through the B line's KillSettler on the plan's own goroutine, never on a
// loop. An unknown outcome is resent with the same plan (same death event
// ID, the kernel's idempotency key) like a position transaction (the same
// asset_tx.unknown_query_attempts_count and unknown_query_backoff_ms), each
// send bounded by the asset commit timeout. The outcome goes back to the
// loop (scene.KillSettled); still unknown after the resends, the loop keeps
// the plan and submits it again. An outcome the loop's task queue refuses
// is lost; the loop's book submits the plan again after
// asset_tx.loop_outcome_timeout_ms (ISS-394).

// settleKill commits plan and hands the outcome to in's loop.
func (s *Service) settleKill(in *instance, plan lootplan.Plan) {
	ctx := context.Background()
	res, err := s.settleResend(ctx, plan)
	if xerr := in.z.Exec(func(t zone.Tick) { in.sc.KillSettled(t, plan.DeathEvent, res, err) }); xerr != nil {
		s.outcomeLost(ctx, "kill settlement outcome not queued", xerr, slog.String("death_event_id", plan.DeathEvent.String()))
	}
}

// settleResend sends plan, resending while its outcome is unknown.
func (s *Service) settleResend(ctx context.Context, plan lootplan.Plan) (lootplan.SettleResult, error) {
	rt := s.deps.Runtime
	for sent := 0; ; sent++ {
		res, err := s.settleOnce(ctx, plan)
		if !settleUnknown(err) || sent >= rt.relocRetries {
			return res, err
		}
		s.deps.Log.Warn(ctx, "kill settlement outcome unknown; resending", slog.String("death_event_id", plan.DeathEvent.String()),
			slog.Int("resend", sent+1), slog.Any("error", err))
		if perr := s.pause(ctx, rt.relocBackoff); perr != nil {
			return res, err
		}
	}
}

func (s *Service) settleOnce(ctx context.Context, plan lootplan.Plan) (lootplan.SettleResult, error) {
	ks := s.deps.Kills
	if ks == nil {
		ks = loot.Unavailable{} // until P2-B06 is wired: every plan refused
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(s.deps.Runtime.handoffWait)*time.Millisecond)
	defer cancel()
	return ks.SettleKill(ctx, plan)
}

// settleUnknown: an error that is not a refusal leaves the outcome unknown.
func settleUnknown(err error) bool {
	var pe *port.Error
	return err != nil && !errors.As(err, &pe)
}
