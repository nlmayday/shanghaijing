package band

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// Empty parameters are refused rather than judged.
func TestEmptyParams(t *testing.T) {
	if err := (Params{}).Validate(); !errors.Is(err, ErrInvalidParams) {
		t.Errorf("Validate: %v", err)
	}
	if _, err := Judge(Params{}, build.Loadout{Node: 1}); err == nil {
		t.Error("Judge accepted empty params")
	}
	if _, err := RulerLoadout(Params{}, "m", build.BandG1, 1); err == nil {
		t.Error("RulerLoadout accepted empty params")
	}
}
