package port

import (
	"bytes"
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

func tickEnvelope() *pb.Envelope {
	return &pb.Envelope{ServerTick: 77, Payload: &pb.Envelope_WorldTickUpdate{WorldTickUpdate: &pb.WorldTickUpdate{
		Moves:            []*pb.EntityMove{{EntityId: 5, Position: &pb.Vec2{XMm: -3, YMm: 9}}},
		ServerTimeUnixMs: 1_700_000_000_000,
	}}}
}

// Wire with a Body is the header followed by Body (ISS-412), byte for byte
// what proto.Marshal gives for the whole envelope, for every header value
// including zeros (omitted, as proto3 does).
func TestWireSplicesBody(t *testing.T) {
	headers := []struct {
		version  uint32
		seq, ack uint64
	}{{1, 1, 0}, {1, 300, 299}, {0, 0, 0}, {7, 1 << 40, 1 << 33}}
	for _, h := range headers {
		env := tickEnvelope()
		body, err := proto.Marshal(env)
		if err != nil {
			t.Fatal(err)
		}
		want := proto.CloneOf(env)
		want.ProtocolVersion, want.Seq, want.Ack = h.version, h.seq, h.ack
		wantB, err := proto.Marshal(want)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Outbound{Envelope: env, Body: append(NewBody(len(body)), body...)}.Wire(h.version, h.seq, h.ack)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, wantB) {
			t.Fatalf("header %+v: got %x, want %x", h, got, wantB)
		}
		if env.GetSeq() != h.seq || env.GetAck() != h.ack || env.GetProtocolVersion() != h.version {
			t.Fatalf("header %+v not written into the envelope: %v", h, env)
		}
	}
}

// Wire uses Body as given, not a fresh encoding of Envelope: the encoding
// is the map loop's, done once.
func TestWireUsesBody(t *testing.T) {
	marker := append(NewBody(2), 0x28, 0x2a) // server_tick = 42
	got, err := Outbound{Envelope: tickEnvelope(), Body: marker}.Wire(1, 2, 0)
	if err != nil {
		t.Fatal(err)
	}
	if want := []byte{0x08, 0x01, 0x10, 0x02, 0x28, 0x2a}; !bytes.Equal(got, want) {
		t.Fatalf("got %x, want %x", got, want)
	}
	if &got[len(got)-1] != &marker[len(marker)-1] {
		t.Fatal("body copied, want the header written in place")
	}
}

// A body without its header room is refused rather than overwritten.
func TestWireRefusesBodyWithoutRoom(t *testing.T) {
	if _, err := (Outbound{Envelope: tickEnvelope(), Body: []byte{0x28, 0x2a}}).Wire(1, 2, 0); err == nil {
		t.Fatal("body without header room accepted")
	}
}

// The header Wire writes is Envelope's fields 1–3 (ISS-412; the rest of the
// envelope is checked in world/sync TestWireFieldsMatchProto).
func TestWireHeaderFieldsMatchProto(t *testing.T) {
	fs := (&pb.Envelope{}).ProtoReflect().Descriptor().Fields()
	for name, num := range map[string]protowire.Number{"protocol_version": envProtocolVersion, "seq": envSeq, "ack": envAck} {
		f := fs.ByName(protoreflect.Name(name))
		if f == nil || f.Number() != num || f.ContainingOneof() != nil {
			t.Fatalf("改了 proto 必须同步 port/wire.go（ISS-412）: Envelope.%s is %v, want field %d", name, f, num)
		}
	}
}

// A frame goes out once: a second Wire on the same body (any copy of the
// Outbound shares it) is an error, and the first result is left intact.
func TestWireOncePerBody(t *testing.T) {
	out := Outbound{Envelope: tickEnvelope(), Body: append(NewBody(2), 0x28, 0x2a)}
	first, err := out.Wire(1, 2, 0)
	if err != nil {
		t.Fatal(err)
	}
	keep := append([]byte(nil), first...)
	copied := out
	if _, err := copied.Wire(1, 3, 1); err == nil {
		t.Fatal("second Wire of one body accepted")
	}
	if !bytes.Equal(first, keep) {
		t.Fatalf("first frame changed to %x by the refused second Wire, was %x", first, keep)
	}
}

// The once-guard costs no allocation.
func TestWireNoAllocs(t *testing.T) {
	env := tickEnvelope()
	bodies := make([][]byte, 0, 200)
	for range 200 {
		bodies = append(bodies, append(NewBody(2), 0x28, 0x2a))
	}
	i := 0
	allocs := testing.AllocsPerRun(100, func() {
		if _, err := (Outbound{Envelope: env, Body: bodies[i]}).Wire(1, uint64(i+1), 0); err != nil {
			t.Fatal(err)
		}
		i++
	})
	if allocs != 0 {
		t.Fatalf("%v allocs per Wire, want 0", allocs)
	}
}
