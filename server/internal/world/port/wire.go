package port

import (
	"fmt"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

// Envelope header field numbers (proto/shj/v1/common.proto); every other
// envelope field has a higher number, so the header encodes first.
const (
	envProtocolVersion protowire.Number = 1
	envSeq             protowire.Number = 2
	envAck             protowire.Number = 3
)

// HeaderRoom is the most the envelope header takes on the wire: one-byte
// tags, a uint32 and two uint64 varints. Outbound.Body starts with this
// much spare room.
const HeaderRoom = 1 + 5 + 1 + 10 + 1 + 10

// NewBody returns an Outbound.Body of HeaderRoom spare bytes with capacity
// for n encoded bytes after them; append the encoding to it.
func NewBody(n int) []byte { return make([]byte, HeaderRoom, HeaderRoom+n) }

// Wire is the frame's bytes as sent on a connection: Envelope with
// protocol_version, seq and ack set to the given values (they are written
// into Envelope too), encoded. With a Body the header is written into its
// spare room, right before the encoding (ISS-412), and the result shares
// Body's array: no copy. Those are the same bytes proto.Marshal gives for
// the envelope: proto3 omits zero scalars and writes fields in number
// order. Call it once per frame.
func (o Outbound) Wire(version uint32, seq, ack uint64) ([]byte, error) {
	o.Envelope.ProtocolVersion, o.Envelope.Seq, o.Envelope.Ack = version, seq, ack
	if o.Body == nil {
		b, err := proto.Marshal(o.Envelope)
		if err != nil {
			return nil, fmt.Errorf("port: encode envelope: %w", err)
		}
		return b, nil
	}
	if len(o.Body) < HeaderRoom {
		return nil, fmt.Errorf("port: body of %d bytes has no header room", len(o.Body))
	}
	var hdr [HeaderRoom]byte
	h := appendVarintField(hdr[:0], envProtocolVersion, uint64(version))
	h = appendVarintField(h, envSeq, seq)
	h = appendVarintField(h, envAck, ack)
	start := HeaderRoom - len(h)
	copy(o.Body[start:], h)
	return o.Body[start:], nil
}

// appendVarintField appends a proto3 varint field, nothing when v is 0.
func appendVarintField(b []byte, num protowire.Number, v uint64) []byte {
	if v == 0 {
		return b
	}
	b = protowire.AppendTag(b, num, protowire.VarintType)
	return protowire.AppendVarint(b, v)
}
