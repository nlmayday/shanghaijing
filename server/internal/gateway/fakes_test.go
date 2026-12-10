package gateway

import (
	"context"
	"io"
	"log/slog"
	"sync"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// testAntiCheat is the formal anti_cheat_rules rate subset
// (data/config/govern/anti_cheat_rules.yaml).
var testAntiCheat = bind.AntiCheat{
	RateBuckets: []bind.RateBucket{
		{CommandClass: "MOVE", RatePerSec: 20, Burst: 30, Action: "DROP"},
		{CommandClass: "CAST", RatePerSec: 10, Burst: 15, Action: "REJECT"},
		{CommandClass: "PICKUP", RatePerSec: 10, Burst: 20, Action: "REJECT"},
		{CommandClass: "INVENTORY", RatePerSec: 10, Burst: 20, Action: "REJECT"},
		{CommandClass: "MARKET_SEARCH", RatePerSec: 2, Burst: 5, Action: "REJECT"},
		{CommandClass: "TRADE", RatePerSec: 2, Burst: 5, Action: "REJECT"},
	},
	RateViolation:      bind.SpeedWindow{Window: 60000, RejectCount: 100, Action: "SIGNAL_AND_DISCONNECT"},
	SignalModelVersion: 1,
}

// fakeRouter records delivered commands and answers with err.
type fakeRouter struct {
	mu   sync.Mutex
	cmds []port.Command
	err  error
	got  chan struct{}
}

func newFakeRouter() *fakeRouter { return &fakeRouter{got: make(chan struct{}, 1024)} }

func (r *fakeRouter) Deliver(cmd port.Command) error {
	r.mu.Lock()
	r.cmds = append(r.cmds, cmd)
	err := r.err
	r.mu.Unlock()
	select {
	case r.got <- struct{}{}:
	default:
	}
	return err
}

func (r *fakeRouter) setErr(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.err = err
}

func (r *fakeRouter) commands() []port.Command {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]port.Command(nil), r.cmds...)
}

// leaveCall is one recorded Leave or ForceLeave.
type leaveCall struct {
	Character port.CharacterID
	Conn      port.ConnID
	Reason    port.LeaveReason
	Force     bool
}

// fakeSessions records leaves; Join answers with joinErr or a snapshot.
type fakeSessions struct {
	log     *callLog // optional
	mu      sync.Mutex
	joins   []port.JoinRequest
	leaves  []leaveCall
	joinErr error
}

func (s *fakeSessions) Join(_ context.Context, req port.JoinRequest) (port.JoinResult, error) {
	s.note("join")
	s.mu.Lock()
	defer s.mu.Unlock()
	s.joins = append(s.joins, req)
	if s.joinErr != nil {
		return port.JoinResult{}, s.joinErr
	}
	return port.JoinResult{Instance: "W01#1", Snapshot: &pb.WorldSnapshot{Reason: pb.SnapshotReason_SNAPSHOT_REASON_ENTER,
		MapId: "W01"}}, nil
}

func (s *fakeSessions) Leave(_ context.Context, c port.CharacterID, conn port.ConnID, r port.LeaveReason) (port.LeaveResult, error) {
	s.note("leave")
	s.mu.Lock()
	defer s.mu.Unlock()
	s.leaves = append(s.leaves, leaveCall{Character: c, Conn: conn, Reason: r})
	return port.LeaveResult{Saved: true}, nil
}

func (s *fakeSessions) ForceLeave(_ context.Context, c port.CharacterID, r port.LeaveReason) (port.LeaveResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.leaves = append(s.leaves, leaveCall{Character: c, Reason: r, Force: true})
	return port.LeaveResult{Saved: true}, nil
}

func (s *fakeSessions) note(call string) {
	if s.log != nil {
		s.log.add(call)
	}
}

func (s *fakeSessions) joinCalls() []port.JoinRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]port.JoinRequest(nil), s.joins...)
}

func (s *fakeSessions) leaveCalls() []leaveCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]leaveCall(nil), s.leaves...)
}

// fakeEmitter records events.
type fakeEmitter struct {
	mu  sync.Mutex
	evs []telemetry.Event
}

func (e *fakeEmitter) Emit(ev telemetry.Event) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.evs = append(e.evs, ev)
	return nil
}

func (e *fakeEmitter) named(name string) []telemetry.Event {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []telemetry.Event
	for _, ev := range e.evs {
		if ev.Name == name {
			out = append(out, ev)
		}
	}
	return out
}

func fieldOf(ev telemetry.Event, key string) (telemetry.Field, bool) {
	for _, f := range ev.Fields {
		if f.Key == key {
			return f, true
		}
	}
	return telemetry.Field{}, false
}

// quietDeps are dependencies for New-only tests.
func quietDeps() Deps {
	calls := &callLog{}
	return Deps{Tickets: &fakeTickets{}, Router: newFakeRouter(), Sessions: &fakeSessions{},
		Leases: &fakeLeases{log: calls, holders: map[int64]string{}}, Characters: &fakeCharacters{log: calls}, TestAccounts: &fakeTestAccounts{}, Telemetry: telemetry.Nop{},
		Clock: clock.System{}, Log: log.New(io.Discard, slog.LevelError)}
}
