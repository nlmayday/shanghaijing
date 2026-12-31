package port

import (
	"errors"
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

// HeaderRoom is the spare room Outbound.Body starts with: one state byte
// (Body[0], bodyFresh until Wire sends the frame) and the most the envelope
// header takes on the wire (one-byte tags, a uint32 and two uint64
// varints). The state byte is never part of the frame.
const HeaderRoom = 1 + maxHeader

const (
	maxHeader = 1 + 5 + 1 + 10 + 1 + 10
	bodyFresh = 0
	bodySent  = 1
)

// ErrBodySent is Wire called again for a frame already sent: Outbound is
// copied by value, but its Body is one frame and goes out once.
var ErrBodySent = errors.New("port: pre-encoded frame already sent")

// NewBody returns an Outbound.Body of HeaderRoom spare bytes with capacity
// for n encoded bytes after them; append the encoding to it.
func NewBody(n int) []byte { return make([]byte, HeaderRoom, HeaderRoom+n) }

// Wire is the frame's bytes as sent on a connection: Envelope with
// protocol_version, seq and ack set to the given values (they are written
// into Envelope too), encoded. With a Body the header is written into its
// spare room, right before the encoding (ISS-412), and the result shares
// Body's array: no copy. Those are the same bytes proto.Marshal gives for
// the envelope: proto3 omits zero scalars and writes fields in number
// order. A Body goes out once: Wire marks it in its state byte (copies of
// the Outbound share it) and refuses it after that with ErrBodySent.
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
	if o.Body[0] != bodyFresh {
		return nil, ErrBodySent
	}
	o.Body[0] = bodySent
	var hdr [maxHeader]byte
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
