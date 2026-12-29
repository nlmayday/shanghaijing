package world

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Position transactions with an unknown outcome. A Relocator answers
// success, a refusal (*port.Error: nothing committed), or anything else (a
// timeout, a lost connection), after which the transaction may or may not
// have committed. The world then resends the same request (same request
// ID, same content: the B line's idempotency returns the first result if
// it did commit) until it gets success or a refusal, at most
// asset_tx.unknown_query_attempts_count resends spaced by
// asset_tx.unknown_query_backoff_ms. Every caller runs on its own
// goroutine, never on a map loop. An outcome still unknown after the
// resends counts as possibly committed: a region exit or teleport is
// rolled back (the rollback resends the same way); a recall is not moved
// and is told WORLD_BUSY (same map: the world's next save rewrites the
// position, relocdb leaves snapshot_at alone).

// The resend bounds (ASSET-TX-V1, read in bindExits).
const (
	relocRetriesParam = "param:ASSET-TX-V1/asset_tx.unknown_query_attempts_count"
	relocBackoffParam = "param:ASSET-TX-V1/asset_tx.unknown_query_backoff_ms"
	// outcomeWaitParam bounds a map loop's wait for an outcome it handed
	// out (ISS-394; outcome_lost.go).
	outcomeWaitParam = "param:ASSET-TX-V1/asset_tx.loop_outcome_timeout_ms"
)

// bindRelocRetry reads the resend bounds: a count of at least 0 and a
// positive backoff.
func (r *Runtime) bindRelocRetry(src bind.Source) error {
	res := bind.Resolver{Src: src}
	v, err := res.Value(relocRetriesParam)
	if err != nil {
		return err
	}
	n, ok := intOf(v)
	if !ok || n < 0 {
		return fmt.Errorf("%s: %v is not a count", relocRetriesParam, v)
	}
	if v, err = res.Value(relocBackoffParam); err != nil {
		return err
	}
	ms, ok := intOf(v)
	if !ok || ms <= 0 {
		return fmt.Errorf("%s: %v is not a positive integer", relocBackoffParam, v)
	}
	r.relocRetries, r.relocBackoff = int(n), num.Millis(ms)
	return r.bindOutcomeWait(src)
}

// bindOutcomeWait reads the loop's outcome wait (after the resend bounds
// and the commit timeout): it must exceed one send's worst case, the
// commit timeout for the first send and each resend plus the backoffs, so
// the loop never hands out again work whose sends may still be running.
func (r *Runtime) bindOutcomeWait(src bind.Source) error {
	v, err := bind.Resolver{Src: src}.Value(outcomeWaitParam)
	if err != nil {
		return err
	}
	ms, ok := intOf(v)
	worst := int64(r.relocRetries+1)*int64(r.handoffWait) + int64(r.relocRetries)*int64(r.relocBackoff)
	if !ok || ms <= worst {
		return fmt.Errorf("%s: %v is not above a send's worst case %d ms", outcomeWaitParam, v, worst)
	}
	r.outcomeWait = num.Millis(ms)
	return r.bindHandoffRun(src)
}

// settle commits rel through the Relocator, each send bounded by the
// commit timeout, resending while the outcome is unknown.
func (s *Service) settle(ctx context.Context, rel port.Relocation) (port.RelocationResult, error) {
	rt := s.deps.Runtime
	for sent := 0; ; sent++ {
		res, err := s.relocateOnce(ctx, rel)
		if !unknown(err) || sent >= rt.relocRetries {
			return res, err
		}
		s.deps.Log.Warn(ctx, "position transaction outcome unknown; resending", slog.Int64("character_id", int64(rel.Character)),
			slog.String("request_id", rel.RequestID), slog.Int("resend", sent+1), slog.String("error", err.Error()))
		if perr := s.pause(ctx, rt.relocBackoff); perr != nil {
			return res, err
		}
	}
}

// relocateOnce sends rel once, bounded by the commit timeout.
func (s *Service) relocateOnce(ctx context.Context, rel port.Relocation) (port.RelocationResult, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(s.deps.Runtime.handoffWait)*time.Millisecond)
	defer cancel()
	return s.deps.Relocator.Relocate(ctx, rel)
}

// unknown reports an error after which the transaction may have
// committed: anything but a refusal.
func unknown(err error) bool {
	var pe *port.Error
	return err != nil && !errors.As(err, &pe)
}

// relocCode is what the player is told about a failed position
// transaction: the refusal's code, WORLD_BUSY when the outcome stayed
// unknown ("传送繁忙，请稍后再试").
func relocCode(err error) pb.ErrorCode {
	if unknown(err) {
		return pb.ErrorCode_ERROR_CODE_WORLD_BUSY
	}
	return port.CodeOf(err)
}

// pauseFor waits d or until ctx ends.
func pauseFor(ctx context.Context, d num.Millis) error {
	t := time.NewTimer(time.Duration(d) * time.Millisecond)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
