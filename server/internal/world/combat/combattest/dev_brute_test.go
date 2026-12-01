package combattest

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// devBruteDeadline is the e2e budget (P1-C14 step 14: standing still, the
// character must die within 30 s, walking time of the monster included).
const devBruteDeadline num.Millis = 30_000

// bitingDistance puts the monster inside its bite range (2 m): the
// fixture's straight pather does not walk monsters, so the test measures
// damage only; walking is the live loop's.
var bitingDistance = api.Vec2{X: 1500}

// The dev training spot's high-damage monster (m_dev_brute, dev and test
// only) kills a freshly created level-1 swordsman who stands still well
// inside the 30 s e2e budget (the walk from its 8 m aggro edge takes ~3 s).
func TestDevBruteKillsStandingLevel1Swordsman(t *testing.T) {
	f := New(t, Options{Seed: 1})
	me := f.Caster(CasterSpec{Class: "qmj", Node: 1})
	f.Monster("m_dev_brute", bitingDistance)
	const budget = devBruteDeadline - 10_000 // leave 10 s for the monster's approach and jitter
	for f.Now() < budget && f.HP(me) > 0 {
		f.Advance(250)
	}
	if f.HP(me) > 0 {
		t.Fatalf("swordsman still has %d HP after %d ms", f.HP(me), f.Now())
	}
	t.Logf("swordsman died at %d ms", f.Now())
}

// An ordinary m101 does not kill the same swordsman in 10 s, so the test
// above really measures the brute's raised damage.
func TestM101IsSlowerThanDevBrute(t *testing.T) {
	f := New(t, Options{Seed: 1})
	me := f.Caster(CasterSpec{Class: "qmj", Node: 1})
	f.Monster("m101", bitingDistance)
	f.Advance(10_000)
	if f.HP(me) <= 0 {
		t.Fatal("m101 killed the standing level-1 swordsman inside 10 s")
	}
}
