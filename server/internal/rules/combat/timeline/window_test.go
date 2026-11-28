package timeline

import (
	"fmt"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// DEC-2026-103: a take-hit window opened by a commit is half-open like the
// kernel's status expiry (combat.InWindow): a hit at the commit instant
// gains, a hit one step before the window closes gains, a hit exactly at
// commit + Window does not. Checked for every take-hit gain of the formal
// manuals (血煞 血战印 / 震脉反击 / 破阵冲), not per skill.
func TestTakeHitWindowHalfOpen(t *testing.T) {
	p, f := loadKernel(t)
	const at num.Millis = 5000
	found := 0
	for _, m := range loadManuals(t).Manuals {
		for i, d := range m.Mechanics.Resources {
			for _, g := range d.Gains {
				for _, s := range g.OnTakeHitAfter {
					found++
					for _, tc := range []struct {
						off  num.Millis
						want int
					}{{0, 1}, {g.Window - p.Step, 1}, {g.Window, 0}} {
						name := fmt.Sprintf("%s/%s/+%d", m.Name, s, tc.off)
						r := started(t, p, manualScenario(m, 60_000), striker(f, m, manualAttack), woodDummy(f, m))
						u := unitOf(t, r, "a")
						u.commits[s] = at
						if err := r.takeHit(u, at+tc.off); err != nil {
							t.Fatalf("%s: %v", name, err)
						}
						if got := r.stacks(u, i, u); got != tc.want {
							t.Errorf("%s: %s stacks %d, want %d (window %d ms)", name, d.Status, got, tc.want, g.Window)
						}
					}
				}
			}
		}
	}
	if found == 0 {
		t.Fatal("no take-hit gain in the formal manuals")
	}
}
