package ai

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// Patrol (P2-A10; 03_content/10 §5.1 稀有巡游, 10 §7): a monster with a
// patrol route walks it while idle, vertex by vertex, turning back at
// either end (the routes are open polylines). It still scans for players
// first. It leaves the route where it engages (Home.Pos), its legal zone
// is within its pool's return radius of the route (路线外 25 m), and after
// a leash reset it walks back to the leave point and patrols on.

// patrol walks an idle patrol monster to its next route vertex, moving on
// to the following one on arrival; an unreachable vertex is skipped.
func (b *Brain) patrol(e *entity.Entity, now num.Millis) {
	m := &e.Mob
	if e.Move.Moving() {
		return
	}
	for range len(m.Patrol) {
		if e.Move.Pos() == m.Patrol[m.PatrolNext] {
			advancePatrol(m)
			continue
		}
		if b.walk(e, m.Patrol[m.PatrolNext], now) {
			return
		}
		advancePatrol(m)
	}
}

// advancePatrol moves PatrolNext one vertex on, turning at the ends.
func advancePatrol(m *entity.Mob) {
	n := len(m.Patrol)
	if n < 2 {
		m.PatrolNext = 0
		return
	}
	if (m.PatrolBack && m.PatrolNext == 0) || (!m.PatrolBack && m.PatrolNext == n-1) {
		m.PatrolBack = !m.PatrolBack
	}
	if m.PatrolBack {
		m.PatrolNext--
	} else {
		m.PatrolNext++
	}
}

// inZone reports whether e stands in its legal zone: within the return
// radius of its patrol route, or of its home point.
func (b *Brain) inZone(e *entity.Entity) bool {
	if len(e.Home.Route) > 0 {
		return geom.NearPolyline(e.Move.Pos(), e.Home.Route, int64(e.Home.ReturnRadius))
	}
	return within(e.Home.Pos, e.Move.Pos(), e.Home.ReturnRadius)
}
