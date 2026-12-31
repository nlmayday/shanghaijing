package gateway

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// ISS-412: a pre-encoded frame sent twice is refused the second time on the
// usual encode-error path (logged with the connection), nothing is queued
// for it, and the next frame keeps the seq run unbroken.
func TestWorldPushBodySentTwiceRefused(t *testing.T) {
	logs := &syncBuf{}
	c := &conn{g: &Gateway{log: log.New(logs, slog.LevelDebug)}, out: make(chan []byte, 16), done: make(chan struct{})}
	c.info.ConnID = "c7"
	out := port.Outbound{Envelope: &pb.Envelope{Payload: &pb.Envelope_WorldTickUpdate{WorldTickUpdate: &pb.WorldTickUpdate{}}},
		Body: append(port.NewBody(2), 0x28, 0x2a)}
	if !c.sendWorldOut(out) {
		t.Fatal("first send refused")
	}
	if c.sendWorldOut(out) {
		t.Fatal("second send of one body accepted")
	}
	if !c.send(&pb.Envelope{}) {
		t.Fatal("next frame refused")
	}
	var seqs []uint64
	for len(c.out) > 0 {
		var env pb.Envelope
		if err := proto.Unmarshal(<-c.out, &env); err != nil {
			t.Fatal(err)
		}
		seqs = append(seqs, env.GetSeq())
	}
	if len(seqs) != 2 || seqs[0] != 1 || seqs[1] != 2 {
		t.Fatalf("queued seqs %v, want [1 2]", seqs)
	}
	if l := logs.String(); !strings.Contains(l, "encode envelope") || !strings.Contains(l, "c7") {
		t.Fatalf("log %q lacks the encode error with the connection", l)
	}
}

// ISS-412: a world push with a pre-encoded body goes out as this
// connection's header followed by that body, held or not; the envelope is
// not encoded again.
func TestWorldPushSendsPreEncodedBody(t *testing.T) {
	c := &conn{out: make(chan []byte, 16), done: make(chan struct{})}
	c.lastSeq.Store(9)
	push := func() port.Outbound {
		return port.Outbound{Envelope: &pb.Envelope{ServerTick: 1, Payload: &pb.Envelope_WorldTickUpdate{WorldTickUpdate: &pb.WorldTickUpdate{}}},
			Body: append(port.NewBody(2), 0x28, 0x2a)} // server_tick = 42: differs from Envelope on purpose
	}
	c.holdWorldPushes()
	if !c.sendWorldOut(push()) {
		t.Fatal("held push refused")
	}
	c.send(&pb.Envelope{})
	c.releaseWorldPushes(true)
	if !c.sendWorldOut(push()) {
		t.Fatal("push refused")
	}
	v := byte(MaxProtocolVersion)
	want := [][]byte{
		{0x08, v, 0x10, 0x01, 0x18, 0x09},
		{0x08, v, 0x10, 0x02, 0x18, 0x09, 0x28, 0x2a},
		{0x08, v, 0x10, 0x03, 0x18, 0x09, 0x28, 0x2a},
	}
	for i, w := range want {
		if got := <-c.out; !bytes.Equal(got, w) {
			t.Fatalf("frame %d: %x, want %x", i, got, w)
		}
	}
}
