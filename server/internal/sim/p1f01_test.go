package sim

import (
	"fmt"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// P1-F01: the P0 simulation kernel reads the formal configuration with the
// P1 runtime fields (recovery, hit angle, telegraph, icons, creatable flag)
// and the sword cultivator's 60 s dummy output does not move from the P0
// values (shj-sim rotation -seed 1 -seeds 8 before P1-F01: qmj_sha 1.8132,
// qmj_qing 1.7752 coefficient per second; static 04 §9.1 1.8983 / 1.8416).
func TestP1F01SwordDummyUnchangedFromP0(t *testing.T) {
	e := formalCombat(t)
	rows, err := ManualOutputs(e, CombatOptions{Seed: 1, Seeds: 8})
	if err != nil {
		t.Fatal(err)
	}
	want := map[build.ManualID]string{"qmj_sha": "1.8132", "qmj_qing": "1.7752"}
	seen := 0
	for _, r := range rows {
		w, ok := want[r.Manual]
		if !ok {
			continue
		}
		seen++
		if got := fmt.Sprintf("%.4f", r.Coef); got != w {
			t.Errorf("%s coefficient per second %s, P0 value %s", r.Manual, got, w)
		}
		if r.DPS <= 0 || r.DepletionMillis() < 60000 {
			t.Errorf("%s: DPS %.1f, depletion %d ms (04 §9.2: not shorter than 60 s)", r.Manual, r.DPS, r.DepletionMillis())
		}
	}
	if seen != 2 {
		t.Fatalf("%d sword manuals in the rotation, want 2", seen)
	}
}
