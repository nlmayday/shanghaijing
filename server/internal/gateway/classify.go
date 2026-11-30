package gateway

import (
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// The payload class is part of the protocol definition (common.proto
// (payload_class) on each Envelope.payload field), never sent on the wire:
// the gateway reads it from the descriptor of the payload type it received.
var (
	payloadOneof  protoreflect.OneofDescriptor
	payloadByNum  map[protoreflect.FieldNumber]pb.PayloadClass
	envelopeDescr = (&pb.Envelope{}).ProtoReflect().Descriptor()
)

func init() {
	payloadOneof = envelopeDescr.Oneofs().ByName("payload")
	fields := payloadOneof.Fields()
	payloadByNum = make(map[protoreflect.FieldNumber]pb.PayloadClass, fields.Len())
	for i := 0; i < fields.Len(); i++ {
		fd := fields.Get(i)
		cls, _ := proto.GetExtension(fd.Options(), pb.E_PayloadClass).(pb.PayloadClass)
		payloadByNum[fd.Number()] = cls
	}
}

// payloadClassOf returns the class of env's payload, UNSPECIFIED for none.
func payloadClassOf(env *pb.Envelope) pb.PayloadClass {
	fd := env.ProtoReflect().WhichOneof(payloadOneof)
	if fd == nil {
		return pb.PayloadClass_PAYLOAD_CLASS_UNSPECIFIED
	}
	return payloadByNum[fd.Number()]
}
