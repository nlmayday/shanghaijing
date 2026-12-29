package scene

import (
	"math"
	"sync/atomic"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Outcomes the loop waits for (ISS-394). Work handed out of the loop
// comes back through zone.Exec, which refuses when the task queue is full;
// the world then loses that outcome. So the loop never waits for one
// forever: after GroundRules.OutcomeWait (asset_tx.loop_outcome_timeout_ms)
// it hands the same work out again with the same idempotency key (the
// plan's death event ID, the pickup's request ID, the drop's expiry, the
// map instance's live drops), and applies the first outcome that comes
// back once. Kill plans wait in loot.Book, expiries in ground.Table;
// pickups and the live drop load here.

// dropLoad is the live drop load state: wanted is raised by DropsStale
// (any goroutine); asked (the latest generation asked for), askAt (when
// to ask again) and loaded (answered up to) belong to the loop.
type dropLoad struct {
	wanted atomic.Uint64
	asked  uint64
	loaded uint64
	askAt  int64
}

// DropsStale tells the loop its ground may miss committed drops (a drop
// placement the task queue refused): it loads its live drops again on its
// next tick. Safe for concurrent use; it never blocks.
func (s *Scene) DropsStale() {
	if s.gnd != nil && s.cfg.LoadDrops != nil {
		s.gnd.load.wanted.Add(1)
	}
}

// DropsLoading reports a live drop load not yet answered (diagnostics and
// tests); call it on the loop.
func (s *Scene) DropsLoading() bool {
	return s.gnd != nil && s.gnd.load.wanted.Load() > s.gnd.load.loaded
}

// DropsLoaded takes the answer to live drop load gen: the drops go back on
// the ground (a drop already there is left as it is) and every load up to
// gen is answered. Call it on the loop.
func (s *Scene) DropsLoaded(t zone.Tick, gen uint64, recs []lootplan.GroundDropRecord) {
	s.RestoreDrops(t, recs)
	if s.gnd != nil && gen > s.gnd.load.loaded {
		s.gnd.load.loaded = gen
	}
}

// groundLoad asks for the live drops while a load is wanted and not
// answered: at once for a new generation, then again after the outcome
// wait.
func (s *Scene) groundLoad(now int64) {
	l := &s.gnd.load
	want := l.wanted.Load()
	if want <= l.loaded || want == l.asked && now < l.askAt {
		return
	}
	l.asked, l.askAt = want, now+s.gnd.rules.OutcomeWait
	if s.gnd.rules.OutcomeWait <= 0 {
		l.askAt = math.MaxInt64 // no outcome wait: ask once per generation
	}
	s.cfg.LoadDrops(want)
}

// pickupsOverdue hands out again every pickup whose outcome has not come
// back by its deadline. No allocation.
func (s *Scene) pickupsOverdue(now int64) {
	if s.cfg.Pickup == nil {
		return
	}
	for _, w := range s.gnd.picks {
		if w.deadline != 0 && now >= w.deadline {
			w.deadline = now + s.gnd.rules.OutcomeWait
			s.cfg.Pickup(w.q)
		}
	}
}
