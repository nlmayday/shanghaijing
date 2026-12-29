package world

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// w01 on the repository configuration really spawns (user play-test: "find
// monsters right away"): after the first steps every pool is at its alive
// limit and the loop metrics count the monsters. In test (and dev) the
// training spot adds 3 m101 and 2 reviving training dummies (dummies are
// not counted as monsters) and the dev-only m_dev_brute pool adds one
// more monster; staging and production load the formal pools
// only. Since 2026-12-16 the elite point EL-QH-1 adds one m104 everywhere.
func TestW01PoolsSpawn(t *testing.T) {
	cases := []struct {
		env      string
		pools    int
		monsters int
		dummies  int
	}{
		// P2-A10: + the qingqiu rare; ISS-330: + the tutorial fox point (4 m101_tut) everywhere;
		// P2-A11: + the region boss m108 everywhere; P2-D04: + the EL-QH-2 elite m105 (one alive).
		{"", 10, 48, 2}, {"dev", 10, 48, 2}, {"staging", 8, 44, 0}, {"production", 8, 44, 0},
	}
	for _, c := range cases {
		h := newHarness(t, newMemStore(), epoch)
		h.rt = formalRuntime(t, Options{Environment: c.env})
		h.s = h.service()
		// ISS-305④: with 8 m spacing a band may need a few steps to find
		// room for its last monsters (retried every step).
		h.steps(20)
		mr := h.rt.maps["w01"]
		if len(mr.pools) != c.pools {
			t.Fatalf("env %q: %d pools, want %d", c.env, len(mr.pools), c.pools)
		}
		if m := h.s.LoopMetrics()["w01"]; m.Monsters != c.monsters {
			t.Fatalf("env %q: %d monsters on w01, want %d", c.env, m.Monsters, c.monsters)
		}
		in := h.s.instances["w01"]
		for _, p := range mr.pools {
			st, ok := in.sc.Spawner().Stats(p.ID)
			if !ok || st.Alive != p.AliveLimit {
				t.Fatalf("env %q pool %s: %+v, want %d alive", c.env, p.ID, st, p.AliveLimit)
			}
		}
		n := 0
		for _, e := range in.sc.Entities().All() {
			if e.Kind == entity.Dummy && e.Revives {
				n++
			}
		}
		if n != c.dummies {
			t.Fatalf("env %q: %d training dummies, want %d", c.env, n, c.dummies)
		}
	}
}
