package main

import (
	"context"
	"sync"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// fakeSessions records leaves.
type fakeSessions struct {
	mu     sync.Mutex
	leaves map[port.CharacterID]port.LeaveReason
	forced map[port.CharacterID]bool
}

func newFakeSessions() *fakeSessions {
	return &fakeSessions{leaves: map[port.CharacterID]port.LeaveReason{}, forced: map[port.CharacterID]bool{}}
}

func (f *fakeSessions) Join(_ context.Context, req port.JoinRequest) (port.JoinResult, error) {
	return port.JoinResult{Instance: "w01#1", Snapshot: &pb.WorldSnapshot{MapId: "w01"}}, nil
}

func (f *fakeSessions) Leave(_ context.Context, c port.CharacterID, _ port.ConnID, r port.LeaveReason) (port.LeaveResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.leaves[c] = r
	return port.LeaveResult{Saved: true}, nil
}

func (f *fakeSessions) ForceLeave(_ context.Context, c port.CharacterID, r port.LeaveReason) (port.LeaveResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.leaves[c], f.forced[c] = r, true
	return port.LeaveResult{Saved: true}, nil
}

// fakeGateway closes a connection the way the gateway does: asynchronously,
// leaving the world through the same sessions object.
type fakeGateway struct {
	mu      sync.Mutex
	codes   map[port.ConnID]pb.ErrorCode
	tracked *trackedSessions
	chars   map[port.ConnID]port.CharacterID
	ignore  bool
}

func (g *fakeGateway) Disconnect(c port.ConnID, code pb.ErrorCode, _ string) {
	g.mu.Lock()
	g.codes[c] = code
	ch, ignore := g.chars[c], g.ignore
	g.mu.Unlock()
	if ignore {
		return
	}
	go func() { _, _ = g.tracked.Leave(context.Background(), ch, c, port.LeaveDisconnect) }()
}

func joinTwo(t *testing.T, ts *trackedSessions) {
	t.Helper()
	for i, c := range []port.ConnID{"c1", "c2"} {
		if _, err := ts.Join(context.Background(), port.JoinRequest{Character: port.CharacterID(i + 1), Conn: c}); err != nil {
			t.Fatal(err)
		}
	}
}

// On a termination signal every connection in the world is told MAINTENANCE
// and closed; each character leaves (final snapshot saved) before drain
// returns, so the process exits only after the saves.
func TestP1D11DrainLeavesEveryoneBeforeExit(t *testing.T) {
	inner := newFakeSessions()
	ts := newTrackedSessions(inner)
	gw := &fakeGateway{codes: map[port.ConnID]pb.ErrorCode{}, tracked: ts, chars: map[port.ConnID]port.CharacterID{"c1": 1, "c2": 2}}
	joinTwo(t, ts)
	if n := ts.online(); n != 2 {
		t.Fatalf("online %d", n)
	}
	if err := drain(context.Background(), ts, gw, time.Second); err != nil {
		t.Fatalf("drain: %v", err)
	}
	if gw.codes["c1"] != pb.ErrorCode_ERROR_CODE_MAINTENANCE || gw.codes["c2"] != pb.ErrorCode_ERROR_CODE_MAINTENANCE {
		t.Errorf("disconnect codes %v", gw.codes)
	}
	if len(inner.leaves) != 2 || len(inner.forced) != 0 || ts.online() != 0 {
		t.Errorf("leaves %v forced %v online %d", inner.leaves, inner.forced, ts.online())
	}
}

// A connection that does not close within the grace period is forced out of
// the world (still saved) and drain reports it.
func TestP1D11DrainForcesStragglers(t *testing.T) {
	inner := newFakeSessions()
	ts := newTrackedSessions(inner)
	gw := &fakeGateway{codes: map[port.ConnID]pb.ErrorCode{}, tracked: ts, chars: map[port.ConnID]port.CharacterID{}, ignore: true}
	joinTwo(t, ts)
	if err := drain(context.Background(), ts, gw, 50*time.Millisecond); err == nil {
		t.Error("drain with stragglers reported no error")
	}
	if !inner.forced[1] || !inner.forced[2] || ts.online() != 0 {
		t.Errorf("forced %v online %d", inner.forced, ts.online())
	}
}

// A late leave from a replaced connection does not untrack the character
// that joined again on a new connection.
func TestP1D11TrackedSessionsIgnoreStaleLeave(t *testing.T) {
	ts := newTrackedSessions(newFakeSessions())
	ctx := context.Background()
	_, _ = ts.Join(ctx, port.JoinRequest{Character: 1, Conn: "old"})
	_, _ = ts.Join(ctx, port.JoinRequest{Character: 1, Conn: "new"})
	_, _ = ts.Leave(ctx, 1, "old", port.LeaveDisconnect)
	if ts.online() != 1 {
		t.Errorf("online %d after a stale leave", ts.online())
	}
	_, _ = ts.ForceLeave(ctx, 1, port.LeaveTakeover)
	if ts.online() != 0 {
		t.Errorf("online %d after force leave", ts.online())
	}
}
