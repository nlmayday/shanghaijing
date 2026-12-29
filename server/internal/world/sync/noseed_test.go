package sync_test

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// P2-A05 (05 §3.3, FR-CBT-006): client presentation randomness can neither
// read nor advance RNG_COMBAT, RNG_LOOT or RNG_GEN, because no message a
// game client can receive carries a seed or stream state: every message
// reachable from Envelope (the WebSocket frame) is walked and no field
// names a seed, an RNG or a stream position.
func TestClientFramesCarryNoSeed(t *testing.T) {
	seen := map[protoreflect.FullName]bool{}
	var bad []string
	var walk func(m protoreflect.MessageDescriptor)
	walk = func(m protoreflect.MessageDescriptor) {
		if seen[m.FullName()] {
			return
		}
		seen[m.FullName()] = true
		fs := m.Fields()
		for i := range fs.Len() {
			f := fs.Get(i)
			name := strings.ToLower(string(f.Name()))
			for _, w := range []string{"seed", "rng", "random"} {
				if strings.Contains(name, w) {
					bad = append(bad, string(m.FullName())+"."+string(f.Name()))
				}
			}
			if f.Message() != nil {
				walk(f.Message())
			}
		}
	}
	walk((&pb.Envelope{}).ProtoReflect().Descriptor())
	if len(seen) < 50 {
		t.Fatalf("walked only %d messages: the walk lost the payloads", len(seen))
	}
	if len(bad) != 0 {
		t.Fatalf("client-reachable fields that look like random state: %v", bad)
	}
}
