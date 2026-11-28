package sim

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// DEC-2026-100: the G1 soul condition follows build_band realm_stages
// through band.StagedSouls: lianqi and zhuji ask only the natal soul (no
// other soul to drop), jindan to huashen one more beside it.
func TestDEC100G1SoulStaged(t *testing.T) {
	ci := condInput(t, 10)
	targets, err := ci.Grad.Targets()
	if err != nil {
		t.Fatal(err)
	}
	want := map[build.RealmID]int{"lianqi": 0, "zhuji": 0, "jindan": 1, "yuanying": 1, "huashen": 1}
	seen := 0
	for _, tg := range targets {
		if tg.Band != build.BandG1 {
			continue
		}
		cw, err := newCondWorld(ci, BaseGradScenario(), tg)
		if err != nil {
			t.Fatal(err)
		}
		seen++
		if got := cw.souls.cb.SoulOthers; got != want[tg.Realm] {
			t.Errorf("G1 %s: %d souls beside the natal one, want %d", tg.Realm, got, want[tg.Realm])
		}
	}
	if seen != len(want) {
		t.Errorf("%d G1 targets, want %d", seen, len(want))
	}
}
