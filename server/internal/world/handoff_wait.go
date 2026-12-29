package world

import (
	"context"
	"fmt"
	"log/slog"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Handoff ends the loop asks about again (ISS-395). Every handoff
// goroutine (a cross-map handoff or teleport, a recall's landing) records
// its run; when it ends the handoff on the source loop it records that
// end (the outcome its position transaction settled) before handing it
// over with zone.Exec. When the hand-over is refused (full task queue),
// the loop asks again after asset_tx.loop_outcome_timeout_ms
// (scene.HandoffStale) and resolveHandoff answers:
//
//   - the run still goes on: nothing (it ends the handoff itself; a lost
//     end is asked about again on the next wait); likewise a run over
//     without an end for this loop (the character left the map);
//   - the run ended: its recorded end again (the same EndHandoff or
//     RecallCommitted; the loop applies it once, a duplicate names a
//     handoff that is over);
//   - no run is known for it (cannot happen while the service runs; kept
//     as the last resort): the database is made the fact first, then the
//     player is put back and told ERROR_CODE_TIMEOUT. A cross-map handoff
//     commits its rollback (the compensation with the same request ID,
//     which voids a forward transaction that never committed), and only
//     once that committed ends the handoff; a recall lands nowhere (same
//     map: the world's next save is the last writer of the position,
//     relocdb) and refunds nothing (logged for audit).
//
// The player is never put back on the source map while the database may
// still move it: a run that goes on is never answered, and the last resort
// answers only after the rollback committed.

// handoffRun is one handoff goroutine's run: key names the handoff, done
// marks it over, end is the end it handed (nil: it ended without one, the
// character left the source map).
type handoffRun struct {
	key  string
	done bool
	end  func(zone.Tick)
}

func exitRunKey(in *instance, id uint64) string { return fmt.Sprintf("%s/exit/%d", in.id, id) }

func recallRunKey(in *instance, channel uint64) string {
	return fmt.Sprintf("%s/recall/%d", in.id, channel)
}

// runBegin records the start of character c's handoff run key.
func (s *Service) runBegin(c port.CharacterID, key string) {
	s.runMu.Lock()
	defer s.runMu.Unlock()
	if s.runs == nil {
		s.runs = map[port.CharacterID]*handoffRun{}
	}
	s.runs[c] = &handoffRun{key: key}
}

// runEnd marks run key over with its end (nil: none to hand).
func (s *Service) runEnd(c port.CharacterID, key string, end func(zone.Tick)) {
	s.runMu.Lock()
	defer s.runMu.Unlock()
	if r := s.runs[c]; r != nil && r.key == key && !r.done {
		r.done, r.end = true, end
	}
}

// runOf is character c's run of key: its end and whether it is over; ok
// false when c has no run of that key.
func (s *Service) runOf(c port.CharacterID, key string) (end func(zone.Tick), done, ok bool) {
	s.runMu.Lock()
	defer s.runMu.Unlock()
	r := s.runs[c]
	if r == nil || r.key != key {
		return nil, false, false
	}
	return r.end, r.done, true
}

// runForget drops character c's run (it left the world).
func (s *Service) runForget(c port.CharacterID) {
	s.runMu.Lock()
	defer s.runMu.Unlock()
	delete(s.runs, c)
}

// resolveHandoff answers in's loop asking about handoff q again.
func (s *Service) resolveHandoff(in *instance, q scene.HandoffQuery) {
	ctx := context.Background()
	key := exitRunKey(in, q.Exit.ID)
	if q.Recall {
		key = recallRunKey(in, q.RecallReq.Channel)
	}
	end, done, ok := s.runOf(q.Character, key)
	switch {
	case ok && end == nil:
		// Still going (it ends the handoff itself), or over without an
		// end for this loop (the character left it): nothing to answer.
		if done {
			s.deps.Log.Warn(ctx, "handoff asked about after its run left the map", slog.Int64("character_id", int64(q.Character)),
				slog.String("run", key))
		}
		return
	case !ok:
		if end = s.lastResort(ctx, in, q); end == nil {
			return
		}
	}
	if err := in.z.Exec(end); err != nil {
		s.outcomeLost(ctx, "handoff end not queued again", err, slog.Int64("character_id", int64(q.Character)))
	}
}

// lastResort makes the database the fact for a handoff no run is known
// for and returns the end that puts the player back; nil while the
// database cannot be settled (asked again on the next wait).
func (s *Service) lastResort(ctx context.Context, in *instance, q scene.HandoffQuery) func(zone.Tick) {
	c := q.Character
	if q.Recall {
		rq := q.RecallReq
		s.deps.Log.Error(ctx, "recall landing unresolved; player kept where it stands, no talisman refunded",
			slog.Int64("character_id", int64(c)), slog.Uint64("channel", rq.Channel), slog.String("use_request_id", rq.UseRequestID))
		return func(t zone.Tick) { in.sc.RecallCommitted(t, rq, pb.ErrorCode_ERROR_CODE_TIMEOUT) }
	}
	r := q.Exit
	if r.RequestID == "" {
		r.RequestID = exitRequestID(in, r)
	}
	if err := s.rollBack(ctx, in, r); err != nil {
		return nil // logged; the loop asks again
	}
	id := r.ID
	return func(t zone.Tick) { in.sc.EndHandoff(t, c, id, pb.ErrorCode_ERROR_CODE_TIMEOUT) }
}

// exitRequestID is the position transaction's request ID of a region exit
// handoff (a teleport's is its asset command's, set by the scene).
func exitRequestID(src *instance, r scene.ExitRequest) string {
	return fmt.Sprintf("handoff:%s:%d:%d", src.id, r.Character, r.Tick)
}
