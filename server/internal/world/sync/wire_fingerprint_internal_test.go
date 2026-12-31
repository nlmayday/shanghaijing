package sync

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

const resync = "改了 proto 必须同步 encode.go（ISS-412）"

// fingerprint is a field as "message number name kind cardinality oneof
// element-type".
func fingerprint(f protoreflect.FieldDescriptor) string {
	oneof, elem := "-", "-"
	if o := f.ContainingOneof(); o != nil && !o.IsSynthetic() {
		oneof = string(o.Name())
	}
	if m := f.Message(); m != nil {
		elem = string(m.FullName())
	}
	return fmt.Sprintf("%s %d %s %s %s %s %s", f.ContainingMessage().FullName(), f.Number(), f.Name(),
		f.Kind(), f.Cardinality(), oneof, elem)
}

func registered() []string {
	out := make([]string, 0, len(wireFields))
	for _, w := range wireFields {
		card := protoreflect.Optional
		if w.list {
			card = protoreflect.Repeated
		}
		oneof, elem := w.oneof, w.elem
		if oneof == "" {
			oneof = "-"
		}
		if elem == "" {
			elem = "-"
		}
		out = append(out, fmt.Sprintf("%s %d %s %s %s %s %s", w.msg, w.num, w.name, w.kind, card, oneof, elem))
	}
	slices.Sort(out)
	return out
}

// described is what the descriptors say about the fields encode.go writes
// or relies on: every field of WorldTickUpdate, and every Envelope field
// outside the payload oneof plus the world_tick_update payload.
func described() []string {
	var out []string
	tu := (&pb.WorldTickUpdate{}).ProtoReflect().Descriptor().Fields()
	for i := range tu.Len() {
		out = append(out, fingerprint(tu.Get(i)))
	}
	env := (&pb.Envelope{}).ProtoReflect().Descriptor().Fields()
	for i := range env.Len() {
		f := env.Get(i)
		if f.ContainingOneof() == nil || f.Number() == envWorldTickUpdate {
			out = append(out, fingerprint(f))
		}
	}
	slices.Sort(out)
	return out
}

// ISS-412: encode.go splices Envelope and WorldTickUpdate by hand. A proto
// change to their fields (new, renumbered, retyped) must fail here, since
// the golden frames cannot show a field the splice never writes.
func TestWireFieldsMatchProto(t *testing.T) {
	got, want := described(), registered()
	if !slices.Equal(got, want) {
		t.Fatalf("%s\nonly in proto:\n  %s\nonly in encode.go wireFields:\n  %s", resync,
			strings.Join(minus(got, want), "\n  "), strings.Join(minus(want, got), "\n  "))
	}
}

// minus is the lines of a not in b.
func minus(a, b []string) []string {
	var out []string
	for _, s := range a {
		if !slices.Contains(b, s) {
			out = append(out, s)
		}
	}
	return out
}

// The envelope header (fields 1–3) encodes before everything else the
// syncer pre-encodes: every payload member has a higher number.
func TestEnvelopePayloadAfterHeader(t *testing.T) {
	env := (&pb.Envelope{}).ProtoReflect().Descriptor().Fields()
	for i := range env.Len() {
		if f := env.Get(i); f.ContainingOneof() != nil && f.Number() <= 3 {
			t.Fatalf("%s: payload %s numbered %d, inside the header", resync, f.Name(), f.Number())
		}
	}
}

// The shared sub-messages are encoded on their own and spliced: that is
// the bytes of the embedded encoding only while no message reachable from
// WorldTickUpdate has a map field (map order is not deterministic).
func TestSharedMessagesHaveNoMaps(t *testing.T) {
	seen := map[protoreflect.FullName]bool{}
	var walk func(m protoreflect.MessageDescriptor)
	walk = func(m protoreflect.MessageDescriptor) {
		if seen[m.FullName()] {
			return
		}
		seen[m.FullName()] = true
		fs := m.Fields()
		for i := range fs.Len() {
			f := fs.Get(i)
			if f.IsMap() {
				t.Fatalf("%s: %s is a map field", resync, f.FullName())
			}
			if f.Message() != nil {
				walk(f.Message())
			}
		}
	}
	walk((&pb.WorldTickUpdate{}).ProtoReflect().Descriptor())
}
