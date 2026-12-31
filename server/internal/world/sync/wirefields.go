package sync

import (
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// wireField is one field of the messages encode.go splices by hand
// (ISS-412), with the number, type and cardinality the splice assumes.
// TestWireFieldsMatchProto compares the list with the proto descriptors:
// a proto change to Envelope or WorldTickUpdate must update encode.go and
// this list together.
type wireField struct {
	msg   protoreflect.FullName
	num   protowire.Number
	name  string
	kind  protoreflect.Kind
	list  bool
	oneof string                // containing oneof, "" for none
	elem  protoreflect.FullName // message type of a message field
}

const (
	envelopeMsg = "shj.v1.Envelope"
	tickMsg     = "shj.v1.WorldTickUpdate"
)

// wireFields: every WorldTickUpdate field, and every Envelope field outside
// the payload oneof plus the world_tick_update payload. protocol_version,
// seq and ack are port.Outbound.Wire's header; request_id stays empty on
// tick pushes, so the body never carries it.
var wireFields = []wireField{
	{msg: envelopeMsg, num: 1, name: "protocol_version", kind: protoreflect.Uint32Kind},
	{msg: envelopeMsg, num: 2, name: "seq", kind: protoreflect.Uint64Kind},
	{msg: envelopeMsg, num: 3, name: "ack", kind: protoreflect.Uint64Kind},
	{msg: envelopeMsg, num: 4, name: "request_id", kind: protoreflect.StringKind},
	{msg: envelopeMsg, num: envServerTick, name: "server_tick", kind: protoreflect.Uint64Kind},
	{msg: envelopeMsg, num: envWorldTickUpdate, name: "world_tick_update", kind: protoreflect.MessageKind,
		oneof: "payload", elem: tickMsg},

	{msg: tickMsg, num: tuEntered, name: "entered", kind: protoreflect.MessageKind, list: true, elem: "shj.v1.EntityAppearance"},
	{msg: tickMsg, num: tuLeft, name: "left", kind: protoreflect.MessageKind, list: true, elem: "shj.v1.EntityLeft"},
	{msg: tickMsg, num: tuMoves, name: "moves", kind: protoreflect.MessageKind, list: true, elem: "shj.v1.EntityMove"},
	{msg: tickMsg, num: tuEvents, name: "events", kind: protoreflect.MessageKind, list: true, elem: "shj.v1.WorldEvent"},
	{msg: tickMsg, num: tuCorrection, name: "correction", kind: protoreflect.MessageKind, elem: "shj.v1.PositionCorrection"},
	{msg: tickMsg, num: tuTruncated, name: "moves_truncated", kind: protoreflect.BoolKind},
	{msg: tickMsg, num: tuServerTime, name: "server_time_unix_ms", kind: protoreflect.Int64Kind},
}
