package gmapi

import (
	"context"
	"sync"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// session is one GM session (the GM page's session header). Debug unlocks,
// manual switches and owned test ranges live in the world under this
// session and end with it (DEC-2026-106①).
type session struct {
	operator string
	lastSeen time.Time
	streams  int
}

type sessions struct {
	mu sync.Mutex
	m  map[string]*session
}

func newSessions() *sessions { return &sessions{m: map[string]*session{}} }

// touch records activity; false when the session belongs to another
// operator.
func (ss *sessions) touch(by port.GMCaller, now time.Time) bool {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	s, ok := ss.m[by.SessionID]
	if !ok {
		ss.m[by.SessionID] = &session{operator: by.Operator, lastSeen: now}
		return true
	}
	if s.operator != by.Operator {
		return false
	}
	s.lastSeen = now
	return true
}

// stream marks an open log stream (+1 / -1); a session with one never idles.
func (ss *sessions) stream(by port.GMCaller, delta int, now time.Time) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	if s, ok := ss.m[by.SessionID]; ok {
		s.streams += delta
		s.lastSeen = now
	}
}

// expire removes and returns the sessions idle for at least idle.
func (ss *sessions) expire(now time.Time, idle time.Duration) []port.GMCaller {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	var out []port.GMCaller
	for id, s := range ss.m {
		if s.streams == 0 && now.Sub(s.lastSeen) >= idle {
			out = append(out, port.GMCaller{SessionID: id, Operator: s.operator})
			delete(ss.m, id)
		}
	}
	return out
}

// Sweep ends the GM sessions idle for SessionIdle: the world drops their
// debug state (when it implements SessionEnder) and each end writes an
// ops.action.executed.
func (s *DebugServer) Sweep() {
	for _, by := range s.sessions.expire(s.cfg.Clock.Now(), s.cfg.SessionIdle) {
		// Until the world implements SessionEnder the end is recorded as
		// FAILED, so lingering debug state is visible in the audit trail.
		err := port.Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "world cannot end GM sessions yet")
		if e, ok := s.cfg.World.(SessionEnder); ok {
			err = e.EndGMSession(context.Background(), by)
		}
		c := &callCtx{by: by, target: "session:" + by.SessionID}
		s.audit("gm-end-"+by.SessionID, "EndSession", c, err)
	}
}

// Run sweeps idle sessions every interval until ctx ends.
func (s *DebugServer) Run(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.Sweep()
		}
	}
}
