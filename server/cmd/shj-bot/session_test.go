package main

import (
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// offlineSession is a session whose connection only queues frames.
func offlineSession() *session {
	s := newSession(sessionConfig{}, poolAccount{Name: "bot_t_1"}, newStats())
	s.c = &conn{out: make(chan outbound, sendQueue), in: make(chan inbound, 1), closed: make(chan struct{}), sentAt: map[uint64]time.Time{}}
	return s
}

func frame(tick uint64, env *pb.Envelope) inbound {
	env.ServerTick = tick
	return inbound{env: env, at: time.Now()}
}

// A tick update that overtakes the snapshot is held and applied after it
// when newer than the snapshot tick (P1-C05②; the client fix 7c4db85).
func TestSessionDeltaBeforeSnapshot(t *testing.T) {
	s := offlineSession()
	s.handle(frame(101, &pb.Envelope{Payload: &pb.Envelope_WorldTickUpdate{WorldTickUpdate: &pb.WorldTickUpdate{
		Entered: []*pb.EntityAppearance{monster(40, 26000, 25000, 100)}}}}))
	s.handle(frame(99, &pb.Envelope{Payload: &pb.Envelope_WorldTickUpdate{WorldTickUpdate: &pb.WorldTickUpdate{
		Entered: []*pb.EntityAppearance{monster(41, 26000, 25000, 100)}}}}))
	s.handle(frame(100, &pb.Envelope{Payload: &pb.Envelope_WorldSnapshot{WorldSnapshot: snapshotFixture()}}))
	if _, ok := s.st.entities[40]; !ok {
		t.Fatal("delta of tick 101 that arrived before the snapshot of tick 100 was lost")
	}
	if _, ok := s.st.entities[41]; ok {
		t.Fatal("delta of tick 99, older than the snapshot, was applied")
	}
}

// Move acceptance latency: an intent is timed until a downlink frame whose
// ack covers its seq; resent unchanged directions are not timed.
func TestSessionMoveLatencyByAck(t *testing.T) {
	s := offlineSession()
	s.noProbe = true
	s.sendDirection(0, s.st.pos, false)
	s.sendDirection(0, s.st.pos, true)
	time.Sleep(5 * time.Millisecond)
	s.handle(inbound{env: &pb.Envelope{Ack: 2, Payload: &pb.Envelope_HeartbeatAck{HeartbeatAck: &pb.HeartbeatAck{}}}, at: time.Now()})
	h := s.stats.lat[classMove]
	if h == nil || h.count() != 1 || h.percentile(100) < 5*time.Millisecond {
		t.Fatalf("move latency samples = %+v, want one sample ≥ 5ms", h)
	}
}
