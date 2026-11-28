package loot

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/soul"
)

// TestStubsReturnNotImplemented references every exported function of the
// package. Replace an entry with a real test when the function is implemented.
func TestStubsReturnNotImplemented(t *testing.T) {
	ev := DeathEvent{EventID: 1, Tier: "normal", Node: 1, GenEventIDs: []uint64{2}}
	calls := map[string]func() error{
		"Params.Validate": func() error { return Params{}.Validate() },
		"ResolveDeath": func() error {
			_, err := ResolveDeath(Params{}, ev, contract.PlatformStreams{})
			return err
		},
		"EnumerateSources": func() error {
			_, err := EnumerateSources(Params{})
			return err
		},
	}
	for name, call := range calls {
		if err := call(); !errors.Is(err, contract.ErrNotImplemented) {
			t.Errorf("%s: got %v, want ErrNotImplemented", name, err)
		}
	}
	// The handoff types: loot fills generation requests for item and soul.
	_ = DeathResult{
		Equipment: []item.GenerateRequest{{GenEventID: 2}},
		Souls:     []soul.GenerateRequest{{GenEventID: 3}},
		Rolls:     []Roll{{Path: []contract.RollStep{{Step: "grade"}}}},
	}
	_ = SourceRoute{}
}
