package main

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gateway"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// drainPoll is how often drain re-checks who is still in the world.
const drainPoll = 20 * time.Millisecond

// trackedSessions wraps the world's enter / leave orchestration and keeps
// which connection each character entered with, so shutdown can close
// exactly the connections that are in the world (the gateway does not
// expose its connection list).
type trackedSessions struct {
	inner gateway.WorldSessions
	mu    sync.Mutex
	conns map[port.CharacterID]port.ConnID
}

var _ gateway.WorldSessions = (*trackedSessions)(nil)

func newTrackedSessions(inner gateway.WorldSessions) *trackedSessions {
	return &trackedSessions{inner: inner, conns: map[port.CharacterID]port.ConnID{}}
}

func (t *trackedSessions) Join(ctx context.Context, req port.JoinRequest) (port.JoinResult, error) {
	res, err := t.inner.Join(ctx, req)
	if err == nil {
		t.mu.Lock()
		t.conns[req.Character] = req.Conn
		t.mu.Unlock()
	}
	return res, err
}

func (t *trackedSessions) Leave(ctx context.Context, c port.CharacterID, conn port.ConnID, r port.LeaveReason) (port.LeaveResult, error) {
	res, err := t.inner.Leave(ctx, c, conn, r)
	t.mu.Lock()
	if t.conns[c] == conn {
		delete(t.conns, c)
	}
	t.mu.Unlock()
	return res, err
}

func (t *trackedSessions) ForceLeave(ctx context.Context, c port.CharacterID, r port.LeaveReason) (port.LeaveResult, error) {
	res, err := t.inner.ForceLeave(ctx, c, r)
	t.mu.Lock()
	delete(t.conns, c)
	t.mu.Unlock()
	return res, err
}

func (t *trackedSessions) online() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.conns)
}

func (t *trackedSessions) snapshot() map[port.CharacterID]port.ConnID {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make(map[port.CharacterID]port.ConnID, len(t.conns))
	for c, conn := range t.conns {
		out[c] = conn
	}
	return out
}

// disconnecter closes a connection with a notice (gateway.Gateway).
type disconnecter interface {
	Disconnect(conn port.ConnID, code pb.ErrorCode, detail string)
}

// drain closes every connection in the world with MAINTENANCE and waits up
// to grace for the characters to leave (the gateway leaves the world, which
// saves the final snapshot, then frees the lease). Characters still in the
// world afterwards are forced out, still saved, and reported.
func drain(ctx context.Context, t *trackedSessions, d disconnecter, grace time.Duration) error {
	for _, conn := range t.snapshot() {
		d.Disconnect(conn, pb.ErrorCode_ERROR_CODE_MAINTENANCE, "server shutting down")
	}
	deadline := time.Now().Add(grace)
	for t.online() > 0 && time.Now().Before(deadline) && ctx.Err() == nil {
		time.Sleep(drainPoll)
	}
	left := t.snapshot()
	if len(left) == 0 {
		return nil
	}
	var firstErr error
	for c := range left {
		if _, err := t.ForceLeave(context.WithoutCancel(ctx), c, port.LeaveDisconnect); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return fmt.Errorf("drain: %d character(s) did not leave within %s and were forced out (first error: %v)", len(left), grace, firstErr)
}
