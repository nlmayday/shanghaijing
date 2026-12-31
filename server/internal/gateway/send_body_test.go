package gateway

import (
	"bytes"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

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
