package gateway

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// callLog records the order of collaborator calls across fakes.
type callLog struct {
	mu    sync.Mutex
	calls []string
}

func (l *callLog) add(s string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls = append(l.calls, s)
}

func (l *callLog) list() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.calls...)
}

func (l *callLog) reset() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls = nil
}

// fakeLeases is an in-memory lease table.
type fakeLeases struct {
	log        *callLog
	mu         sync.Mutex
	holders    map[int64]string
	acquireErr error
	ttls       []time.Duration
}

func (f *fakeLeases) AcquireLease(_ context.Context, c, _ int64, holder string, ttl time.Duration) (bool, error) {
	f.log.add("acquire")
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.acquireErr != nil {
		return false, f.acquireErr
	}
	f.ttls = append(f.ttls, ttl)
	if _, held := f.holders[c]; held {
		return false, nil
	}
	f.holders[c] = holder
	return true, nil
}

func (f *fakeLeases) RenewLease(_ context.Context, c, _ int64, holder string, _ time.Duration) (bool, error) {
	f.log.add("renew")
	f.mu.Lock()
	defer f.mu.Unlock()
	h, held := f.holders[c]
	if !held {
		f.holders[c] = holder
		return true, nil
	}
	return h == holder, nil
}

func (f *fakeLeases) ReleaseLease(_ context.Context, c, _ int64, holder string) error {
	f.log.add("release")
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.holders[c] == holder {
		delete(f.holders, c)
	}
	return nil
}

func (f *fakeLeases) holder(c int64) (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	h, ok := f.holders[c]
	return h, ok
}

func (f *fakeLeases) set(c int64, h string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.holders[c] = h
}

// fakeCharacters serves character rows.
type fakeCharacters struct {
	log      *callLog
	mu       sync.Mutex
	err      error
	loginErr error
	// loginGate, when set, holds RecordLogin until it is closed (a slow
	// database write).
	loginGate chan struct{}
	logins    []loginCall
}

// loginCall is one RecordLogin call.
type loginCall struct {
	character int64
	at        time.Time
}

func (f *fakeCharacters) RecordLogin(_ context.Context, id int64, at time.Time) error {
	f.log.add("login")
	if f.loginGate != nil {
		<-f.loginGate
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.logins = append(f.logins, loginCall{character: id, at: at})
	return f.loginErr
}

func (f *fakeCharacters) loginCalls() []loginCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]loginCall(nil), f.logins...)
}

func (f *fakeCharacters) CharacterByID(_ context.Context, id int64) (account.Character, error) {
	f.log.add("profile")
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return account.Character{}, f.err
	}
	acct := id / 100
	return account.Character{ID: id, AccountID: acct, ClassID: "qmj", DisplayName: "青云", Lifecycle: account.LifecycleActive,
		Appearance: map[string]string{"preset_id": "p1"}}, nil
}

func enterEnv(seq uint64) *pb.Envelope {
	return &pb.Envelope{ProtocolVersion: 2, Seq: seq, RequestId: fmt.Sprintf("e-%d", seq),
		Payload: &pb.Envelope_EnterWorldRequest{EnterWorldRequest: &pb.EnterWorldRequest{}}}
}

// Entering runs: (ticket already authenticated) lease, profile, join (the
// world loads the saved state inside Join), then the initial snapshot with
// the same request_id; a second EnterWorldRequest is refused.
func TestEnterWorldOrderAndSnapshot(t *testing.T) {
	f := newFixture(t)
	c, id := f.handshaken(t, "good")
	f.calls.reset()
	c.sendEnvelope(enterEnv(2))
	e := c.readEnvelope()
	if e.GetWorldSnapshot().GetMapId() != "W01" || e.GetRequestId() != "e-2" {
		t.Fatalf("snapshot reply %v", e)
	}
	if got := strings.Join(f.calls.list(), ","); got != "acquire,profile,join,login" {
		t.Errorf("order %s", got)
	}
	if h, ok := f.leases.holder(701); !ok || h != "node-1:"+id+":2" {
		t.Errorf("lease holder %q %v", h, ok)
	}
	if ttl := f.leases.ttls[0]; ttl != 15*time.Second {
		t.Errorf("lease ttl %v, want net.disconnect_timeout_ms", ttl)
	}
	j := f.sessions.joinCalls()[0]
	if j.Character != 701 || string(j.Conn) != id || j.SessionVersion != 2 || j.RequestID != "e-2" ||
		j.Profile.Account != 7 || j.Profile.Name != "青云" || j.Profile.ClassID != "qmj" || j.Profile.AppearanceID != "p1" {
		t.Errorf("join %+v", j)
	}
	c.sendEnvelope(enterEnv(3))
	if e := c.readEnvelope(); e.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_WORLD_ALREADY_ENTERED || e.GetRequestId() != "e-3" {
		t.Errorf("second enter %v", e)
	}
	if n := len(f.router.commands()); n != 0 {
		t.Errorf("%d enter requests reached the router", n)
	}
}

// The initial snapshot is the first thing the client gets after entering:
// the last login stamp is a database write that must not sit between the
// join and the snapshot (the world already pushes tick updates once joined,
// and a slow write let one overtake the snapshot on the dev stores).
func TestEnterWorldSnapshotDoesNotWaitForLastLoginStamp(t *testing.T) {
	f := newFixture(t)
	gate := make(chan struct{})
	f.characters.loginGate = gate
	c, _ := f.handshaken(t, "good")
	c.sendEnvelope(enterEnv(2))
	snap := c.readEnvelope().GetWorldSnapshot() // would time out while the stamp is held
	if snap == nil {
		t.Fatal("first envelope after entering is not the world snapshot")
	}
	close(gate)
	waitFor(t, func() bool { return len(f.characters.loginCalls()) == 1 })
}

// A successful entry stamps the character's last login with the platform
// clock, once; a failed entry stamps nothing; a failing stamp does not
// stop the entry (the select card is cosmetic).
func TestEnterWorldRecordsLastLogin(t *testing.T) {
	f := newFixture(t)
	c, _ := f.handshaken(t, "good")
	f.characters.loginErr = errors.New("db down")
	c.sendEnvelope(enterEnv(2))
	if c.readEnvelope().GetWorldSnapshot() == nil {
		t.Fatal("a failing login stamp stopped the entry")
	}
	waitFor(t, func() bool { return len(f.characters.loginCalls()) >= 1 })
	got := f.characters.loginCalls()
	if len(got) != 1 || got[0].character != 701 || !got[0].at.Equal(f.clk.Now()) {
		t.Fatalf("login calls %+v, want one for 701 at %v", got, f.clk.Now())
	}

	f2 := newFixture(t)
	c2, _ := f2.handshaken(t, "good")
	f2.sessions.joinErr = port.Errorf(pb.ErrorCode_ERROR_CODE_WORLD_MAP_UNAVAILABLE, "w01 not loaded")
	c2.sendEnvelope(enterEnv(2))
	if e := c2.readEnvelope(); e.GetError() == nil {
		t.Fatalf("reply %v", e)
	}
	if n := len(f2.characters.loginCalls()); n != 0 {
		t.Errorf("%d login stamps after a failed entry", n)
	}
}

// Any failing step releases the lease and answers its code; the
// connection stays open (the player stays on character select).
func TestEnterWorldFailureReleasesLease(t *testing.T) {
	cases := []struct {
		name    string
		setup   func(*fixture)
		code    pb.ErrorCode
		release bool
	}{
		{"redis down", func(f *fixture) { f.leases.acquireErr = errors.New("redis down") }, pb.ErrorCode_ERROR_CODE_UNAVAILABLE, false},
		{"lease held", func(f *fixture) { f.leases.set(701, "node-2:c9:2") }, pb.ErrorCode_ERROR_CODE_CHARACTER_LEASE_HELD, false},
		{"profile db down", func(f *fixture) { f.characters.err = errors.New("db down") }, pb.ErrorCode_ERROR_CODE_UNAVAILABLE, true},
		{"profile missing", func(f *fixture) { f.characters.err = account.ErrNotFound }, pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND, true},
		{"world state db down", func(f *fixture) {
			f.sessions.joinErr = port.Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "load: db down")
		}, pb.ErrorCode_ERROR_CODE_UNAVAILABLE, true},
		{"map unavailable", func(f *fixture) {
			f.sessions.joinErr = port.Errorf(pb.ErrorCode_ERROR_CODE_WORLD_MAP_UNAVAILABLE, "w01 not loaded")
		}, pb.ErrorCode_ERROR_CODE_WORLD_MAP_UNAVAILABLE, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			c, _ := f.handshaken(t, "good")
			tc.setup(f)
			f.calls.reset()
			c.sendEnvelope(enterEnv(2))
			if e := c.readEnvelope(); e.GetError().GetCode() != tc.code || e.GetRequestId() != "e-2" {
				t.Fatalf("reply %v, want %v", e, tc.code)
			}
			calls := strings.Join(f.calls.list(), ",")
			if got := strings.HasSuffix(calls, "release"); got != tc.release {
				t.Errorf("calls %s, release expected %v", calls, tc.release)
			}
			if tc.release {
				if _, held := f.leases.holder(701); held {
					t.Error("lease still held after a failed enter")
				}
			}
			barrier(t, c, 3) // still connected
		})
	}
}

// One character's lease is held by one connection at a time: a lease held
// elsewhere refuses the entry; on this node a newer connection of the
// same session replaces the older one first (P1-B11), so the lease then
// names the newer connection only.
func TestLeaseHeldByOneConnection(t *testing.T) {
	f := newFixture(t)
	c1, _ := f.handshaken(t, "good")
	c1.sendEnvelope(enterEnv(2))
	if c1.readEnvelope().GetWorldSnapshot() == nil {
		t.Fatal("first connection did not enter")
	}
	c2, id2 := f.handshaken(t, "good2") // same character 701
	c2.sendEnvelope(enterEnv(2))
	readUntil(t, c1, func(e *pb.Envelope) bool { return e.GetDisconnectNotice() != nil })
	c1.expectClosed()
	if c2.readEnvelope().GetWorldSnapshot() == nil {
		t.Fatal("second connection did not enter")
	}
	if h, _ := f.leases.holder(701); h != "node-1:"+id2+":2" {
		t.Errorf("lease holder %q", h)
	}
}

// Heartbeats renew the lease (TTL net.disconnect_timeout_ms); closing
// leaves the map first (final save) and only then releases the lease.
func TestLeaseRenewedAndReleasedAfterLeave(t *testing.T) {
	f := newFixture(t)
	c, _ := f.handshaken(t, "good")
	c.sendEnvelope(enterEnv(2))
	c.readEnvelope()
	f.calls.reset()
	barrier(t, c, 3)
	if got := strings.Join(f.calls.list(), ","); got != "renew" {
		t.Errorf("heartbeat calls %s", got)
	}
	_ = c.nc.Close()
	waitFor(t, func() bool { _, held := f.leases.holder(701); return !held })
	if got := strings.Join(f.calls.list(), ","); got != "renew,leave,release" {
		t.Errorf("close calls %s", got)
	}
}

// A lease found held by another connection at renewal ends this one
// without touching the other's lease.
func TestLeaseLostDisconnects(t *testing.T) {
	f := newFixture(t)
	c, _ := f.handshaken(t, "good")
	c.sendEnvelope(enterEnv(2))
	c.readEnvelope()
	f.leases.set(701, "node-2:c9:3")
	c.sendEnvelope(heartbeatEnv(3, 1))
	var notice *pb.DisconnectNotice
	for notice == nil {
		notice = c.readEnvelope().GetDisconnectNotice()
	}
	if notice.GetCode() != pb.ErrorCode_ERROR_CODE_CHARACTER_LEASE_HELD {
		t.Errorf("notice %v", notice)
	}
	waitFor(t, func() bool { return len(f.sessions.leaveCalls()) == 1 })
	if h, _ := f.leases.holder(701); h != "node-2:c9:3" {
		t.Errorf("other lease touched: %q", h)
	}
}
