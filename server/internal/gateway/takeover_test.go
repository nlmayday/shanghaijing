package gateway

import (
	"context"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// readUntil returns the first envelope satisfying ok, skipping others.
func readUntil(t *testing.T, c *wsClient, ok func(*pb.Envelope) bool) *pb.Envelope {
	t.Helper()
	for {
		if e := c.readEnvelope(); ok(e) {
			return e
		}
	}
}

// Ending the older sessions of an account (confirmed takeover): the old
// connection gets SessionTakenOver{OTHER_DEVICE, at} and is closed, any
// command it sends afterwards is refused, its character leaves the map
// with reason TAKEOVER (final save) and releases the lease, and only then
// does EndOlderSessions return. The account's newer session and other
// accounts are untouched.
func TestTakeoverEndsOldConnection(t *testing.T) {
	f := newFixture(t)
	old, _ := f.handshaken(t, "good") // account 7, session version 2
	old.sendEnvelope(enterEnv(2))
	if old.readEnvelope().GetWorldSnapshot() == nil {
		t.Fatal("old connection did not enter")
	}
	newer, _ := f.handshaken(t, "good3") // account 7, session version 3
	stranger, _ := f.handshaken(t, "other")
	f.calls.reset()
	done := make(chan error, 1)
	go func() {
		done <- f.g.EndOlderSessions(context.Background(), 7, 3, pb.TakeoverReason_TAKEOVER_REASON_OTHER_DEVICE)
	}()
	e := readUntil(t, old, func(e *pb.Envelope) bool { return e.GetSessionTakenOver() != nil || e.GetDisconnectNotice() != nil })
	sto := e.GetSessionTakenOver()
	if sto.GetReason() != pb.TakeoverReason_TAKEOVER_REASON_OTHER_DEVICE || sto.GetAtUnixMs() != f.clk.Now().UnixMilli() {
		t.Fatalf("taken-over notice %v", e)
	}
	_ = old.writeFrame(true, opBinary, mustMarshal(t, skillEnv(3))) // refused: the session is revoked
	old.expectClosed()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("EndOlderSessions: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("EndOlderSessions did not return")
	}
	if got := strings.Join(f.calls.list(), ","); got != "leave,release" {
		t.Errorf("calls before return %q, want leave then release", got)
	}
	if lc := f.sessions.leaveCalls(); len(lc) != 1 || lc[0].Reason != port.LeaveTakeover || lc[0].Character != 701 {
		t.Errorf("leaves %+v", lc)
	}
	if _, held := f.leases.holder(701); held {
		t.Error("old lease still held")
	}
	if n := len(f.router.commands()); n != 0 {
		t.Errorf("%d commands of the revoked connection delivered", n)
	}
	barrier(t, newer, 2)
	barrier(t, stranger, 2)
}

// With no connection of the account on this node it returns at once.
func TestTakeoverWithoutConnections(t *testing.T) {
	f := newFixture(t)
	if err := f.g.EndOlderSessions(context.Background(), 9, 5, pb.TakeoverReason_TAKEOVER_REASON_OTHER_DEVICE); err != nil {
		t.Fatal(err)
	}
}

func mustMarshal(t *testing.T, env *pb.Envelope) []byte {
	t.Helper()
	b, err := proto.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
