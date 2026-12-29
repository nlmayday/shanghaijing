package scene

import (
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Handoffs waiting for their end (ISS-395). A recall's landing and a
// cross-map handoff's failure come back through zone.Exec, which refuses
// when the task queue is full; the player would stay handing off (moving,
// casting, picking, exits and recall locked) until it reconnects. The loop
// records every handoff it hands out and, while one still waits after
// Config.HandoffWait (asset_tx.loop_outcome_timeout_ms), hands it to
// Config.HandoffStale again, once per wait: the world answers with the
// outcome its position transaction settled (EndHandoff, RecallCommitted).
// An outcome only ends the handoff it names, so a late duplicate or an
// older handoff's outcome changes nothing.

// HandoffQuery is a handoff still waiting for its end: a cross-map handoff
// (Exit) or a recall's landing (Recall set, RecallReq).
type HandoffQuery struct {
	Character port.CharacterID
	Exit      ExitRequest
	Recall    bool
	RecallReq RecallRequest
}

// handoffWait is a recorded handoff and when to ask about it again (0:
// never, without a wait).
type handoffWait struct {
	q      HandoffQuery
	askAt  int64
	recall bool
}

// awaitHandoff records the handoff q handed out at now.
func (s *Scene) awaitHandoff(now int64, q HandoffQuery) {
	if s.handoffs == nil {
		s.handoffs = map[port.CharacterID]*handoffWait{}
	}
	w := &handoffWait{q: q, recall: q.Recall}
	if s.cfg.HandoffWait > 0 {
		w.askAt = now + s.cfg.HandoffWait
	}
	s.handoffs[q.Character] = w
}

// waiting reports whether w is still e's handoff in progress.
func (w *handoffWait) waiting(e *entity.Entity) bool {
	if !e.Handoff {
		return false
	}
	if w.recall {
		return e.HandoffID == 0
	}
	return e.HandoffID == w.q.Exit.ID
}

// recallWaiting is character c's recall wait for channel ch, nil when c
// waits for no such recall.
func (s *Scene) recallWaiting(c port.CharacterID, ch uint64) *handoffWait {
	w := s.handoffs[c]
	if w == nil || !w.recall || w.q.RecallReq.Channel != ch {
		return nil
	}
	return w
}

// handoffsOverdue forgets the handoffs that ended (or whose player left)
// and asks again about every one still waiting past its wait. No
// allocation.
func (s *Scene) handoffsOverdue(now int64) {
	for c, w := range s.handoffs {
		e, ok := s.ents.ByCharacter(c)
		if !ok || !w.waiting(e) {
			delete(s.handoffs, c)
			continue
		}
		if w.askAt == 0 || now < w.askAt || s.cfg.HandoffStale == nil {
			continue
		}
		w.askAt = now + s.cfg.HandoffWait
		s.cfg.HandoffStale(w.q)
	}
}
