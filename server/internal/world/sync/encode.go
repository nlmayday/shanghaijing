package sync

import (
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// ISS-412: a tick's frames differ per observer, but most of what they carry
// is the same message for every observer of an entity (one EntityMove, one
// appearance per stance, one event or redacted copy per mask). The map loop
// encodes each such message once per tick and splices its bytes into every
// frame that carries it; the envelope header (protocol_version, seq, ack)
// is stamped per connection by the gateway (port.Outbound.Wire). The
// output is byte for byte what proto.Marshal gives for the whole envelope:
// fields in number order, embedded messages as tag, length, bytes.
//
// The cache is owned by the loop and reset every flush; the shared
// messages are immutable for the tick (package doc), so a pointer names
// one encoding.

// Envelope and WorldTickUpdate field numbers (proto/shj/v1); wirefields.go
// registers every field the splice assumes, checked against the descriptors.
const (
	envServerTick      protowire.Number = 5
	envWorldTickUpdate protowire.Number = 201

	tuEntered    protowire.Number = 1
	tuLeft       protowire.Number = 2
	tuMoves      protowire.Number = 3
	tuEvents     protowire.Number = 4
	tuCorrection protowire.Number = 5
	tuTruncated  protowire.Number = 6
	tuServerTime protowire.Number = 7
)

// frameEnc is this tick's wire encoding state.
type frameEnc struct {
	arena []byte                   // this tick's shared encodings
	byMsg map[proto.Message][]byte // appearances and events, by message
	frame []byte                   // scratch: one observer's tick update
	// moves are the entities whose moves the observer being built carries,
	// in u.Moves order (their encodings live in entState).
	moves   []*entState
	encodes int // shared sub-messages encoded this tick
}

// reset forgets the last tick's encodings.
func (f *frameEnc) reset() {
	f.arena = f.arena[:0]
	clear(f.byMsg)
	f.encodes = 0
}

// encode appends m to the arena and returns its bytes.
func (f *frameEnc) encode(m proto.Message) ([]byte, error) {
	start := len(f.arena)
	var err error
	f.arena, err = proto.MarshalOptions{}.MarshalAppend(f.arena, m)
	if err != nil {
		f.arena = f.arena[:start]
		return nil, err
	}
	f.encodes++
	return f.arena[start:len(f.arena):len(f.arena)], nil
}

// shared is m's encoding for this tick, encoded on first use.
func (f *frameEnc) shared(m proto.Message) ([]byte, error) {
	if b, ok := f.byMsg[m]; ok {
		return b, nil
	}
	b, err := f.encode(m)
	if err != nil {
		return nil, err
	}
	if f.byMsg == nil {
		f.byMsg = map[proto.Message][]byte{}
	}
	f.byMsg[m] = b
	return b, nil
}

// move is the encoding of u.Moves[i], m: its entity's, encoded once.
func (f *frameEnc) move(i int, m *pb.EntityMove) ([]byte, error) {
	if i >= len(f.moves) || f.moves[i].move != m {
		return f.shared(m) // not recorded by moves(): by message
	}
	st := f.moves[i]
	if st.moveEnc == nil {
		b, err := f.encode(m)
		if err != nil {
			return nil, err
		}
		st.moveEnc = b
	}
	return st.moveEnc, nil
}

// tickBody is the envelope {server_tick: seq, world_tick_update: u}
// encoded (port.Outbound.Body), nil when a message does not encode (the
// gateway then encodes the envelope itself and reports the error).
func (f *frameEnc) tickBody(seq uint64, u *pb.WorldTickUpdate) []byte {
	b, err := f.tickUpdate(f.frame[:0], u)
	f.frame = b[:0]
	if err != nil {
		return nil
	}
	n := protowire.SizeTag(envWorldTickUpdate) + protowire.SizeBytes(len(b))
	if seq != 0 {
		n += protowire.SizeTag(envServerTick) + protowire.SizeVarint(seq)
	}
	body := port.NewBody(n)
	if seq != 0 {
		body = protowire.AppendTag(body, envServerTick, protowire.VarintType)
		body = protowire.AppendVarint(body, seq)
	}
	body = protowire.AppendTag(body, envWorldTickUpdate, protowire.BytesType)
	return protowire.AppendBytes(body, b)
}

// tickUpdate appends u's encoding to b, shared parts from the cache.
func (f *frameEnc) tickUpdate(b []byte, u *pb.WorldTickUpdate) ([]byte, error) {
	var err error
	for _, a := range u.Entered {
		if b, err = f.appendShared(b, tuEntered, a); err != nil {
			return b, err
		}
	}
	for _, l := range u.Left {
		if b, err = appendOwn(b, tuLeft, l); err != nil {
			return b, err
		}
	}
	for i, m := range u.Moves {
		enc, err := f.move(i, m)
		if err != nil {
			return b, err
		}
		b = appendEmbedded(b, tuMoves, enc)
	}
	for _, ev := range u.Events {
		if b, err = f.appendShared(b, tuEvents, ev); err != nil {
			return b, err
		}
	}
	if u.Correction != nil {
		if b, err = appendOwn(b, tuCorrection, u.Correction); err != nil {
			return b, err
		}
	}
	if u.MovesTruncated {
		b = protowire.AppendTag(b, tuTruncated, protowire.VarintType)
		b = protowire.AppendVarint(b, 1)
	}
	if u.ServerTimeUnixMs != 0 {
		b = protowire.AppendTag(b, tuServerTime, protowire.VarintType)
		b = protowire.AppendVarint(b, uint64(u.ServerTimeUnixMs))
	}
	return b, nil
}

func (f *frameEnc) appendShared(b []byte, num protowire.Number, m proto.Message) ([]byte, error) {
	enc, err := f.shared(m)
	if err != nil {
		return b, err
	}
	return appendEmbedded(b, num, enc), nil
}

// appendOwn appends a message only this observer gets, encoded in place.
func appendOwn(b []byte, num protowire.Number, m proto.Message) ([]byte, error) {
	b = protowire.AppendTag(b, num, protowire.BytesType)
	b = protowire.AppendVarint(b, uint64(proto.Size(m)))
	return proto.MarshalOptions{}.MarshalAppend(b, m)
}

// appendEmbedded appends an embedded message field from its encoding.
func appendEmbedded(b []byte, num protowire.Number, enc []byte) []byte {
	b = protowire.AppendTag(b, num, protowire.BytesType)
	return protowire.AppendBytes(b, enc)
}
