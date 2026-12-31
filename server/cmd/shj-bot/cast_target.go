package main

import "github.com/nlmayday/shanghaijing/server/internal/rules/geom"

// castRangeMarginMm is how far inside a skill's range the bot must stand
// to cast. The server measures centre to centre at the moment it handles
// the cast (cast/machine.go within, no entity radius), against its own
// positions; the bot's view of both ends lags by a tick or two (a monster
// walking away at a few m/s is 0.2-0.4 m further by then). Smaller than
// attackMarginMm, so a bot that walked up to attack range never stands
// outside the cast reach. A bot parameter, not game data.
const castRangeMarginMm = 400

// withinCastReach reports whether a cast of range rangeMm is safe from
// self at tgt: distance at most range minus the margin. An unknown range
// (<= 0) never blocks; a range below the margin allows only point blank
// (reach floored at 0).
func withinCastReach(self, tgt geom.Pt, rangeMm int64) bool {
	if rangeMm <= 0 {
		return true
	}
	reach := max(rangeMm-castRangeMarginMm, 0)
	return geom.Dist2(self, tgt) <= reach*reach
}

// castTarget returns the target's view when it can still be cast at: in the
// bot's view, alive and not already refused as a target. Every cast path
// that targets an entity checks this first.
func (s *session) castTarget(id uint64) *entityView {
	e := s.st.entities[id]
	if e == nil || !e.alive || e.dropped {
		return nil
	}
	return e
}
