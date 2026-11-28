package bind

import (
	"errors"
	"strings"
	"testing"
)

// P1-S02 contract: the runtime bindings compile and report that P1-D01 has
// not filled them in yet.
func TestRuntimeBindingsNotBoundYet(t *testing.T) {
	errs := map[string]error{}
	_, errs[WorldRuntimeSet] = BindWorldRuntime(nil)
	_, errs[WorldNetSet] = BindWorldNet(nil)
	_, errs[AuthRateSet] = BindAuthRate(nil)
	_, errs[AntiCheatTable] = BindAntiCheat(nil)
	for name, err := range errs {
		if !errors.Is(err, ErrNotBound) || !strings.Contains(err.Error(), name) || !strings.Contains(err.Error(), taskP1D01) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
