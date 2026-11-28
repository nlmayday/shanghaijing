package contract

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
)

func TestNotImplementedWrapsSentinel(t *testing.T) {
	err := NotImplemented("pkg.Func")
	if !errors.Is(err, ErrNotImplemented) {
		t.Fatalf("NotImplemented does not wrap the sentinel: %v", err)
	}
	if err.Error() != "pkg.Func: "+ErrNotImplemented.Error() {
		t.Fatalf("message %q lacks the function name", err)
	}
}

// PlatformStreams must hand out exactly the platform streams, so a formula
// fed PlatformStreams replays like one that derives streams itself.
func TestPlatformStreamsMatchPlatform(t *testing.T) {
	var s Streams = PlatformStreams{}
	cases := []struct {
		name      string
		got, want rng.Stream
	}{
		{"combat", s.Combat(7, 3, "crit"), rng.NewCombat(7, 3, "crit")},
		{"loot", s.Loot(7, 3), rng.NewLoot(7, 3)},
		{"gen", s.Gen(7, 3), rng.NewGen(7, 3)},
	}
	for _, tc := range cases {
		if tc.got.Uint64() != tc.want.Uint64() || tc.got.Audit() != tc.want.Audit() {
			t.Errorf("%s stream differs from platform derivation", tc.name)
		}
	}
}

func TestRollStepCarriesStreamAudit(t *testing.T) {
	st := rng.NewGen(9, 1)
	v := st.Uint64()
	step := RollStep{Step: "grade", Stream: st.Audit(), Value: v, PoolID: "p", FilteredPoolHash: "h", Result: "r"}
	if step.Stream.Purpose != rng.Gen || step.Stream.Draws != 1 {
		t.Fatalf("audit not recorded: %+v", step.Stream)
	}
}
