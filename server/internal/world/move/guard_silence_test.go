package move_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// diag-drift (build a08f5439) showed the observer's view of a player 7.7 m
// off the player's own prediction for seconds with no correction. Whatever
// the cause, the guard must not stay silent: while a client keeps walking
// away from a stationary authority (reports every 200 ms at 4.5 m/s, the
// corrections never applied), DRIFT comes once the gap passes
// client_correction_m and again at least every resync window (2 ×
// lag_threshold_ms) plus one report interval.
func TestGuardSustainedDriftNeverSilent(t *testing.T) {
	g, r := newGuard(t)
	const report, walk = 200, 4500 // ms, mm/s
	gap := 2*r.Lag + report
	var first, last num.Millis = -1, -1
	for at := num.Millis(50); at <= 8000; at += 50 {
		g.Record(home, at)
		if at%report != 0 {
			continue
		}
		claim := geom.Pt{X: home.X, Y: home.Y + int64(at)*walk/1000}
		v := g.Check(r, at, speed, home, claim, false, open)
		off := claim.Y - home.Y
		if v.Reason == reasonDrift {
			if first < 0 {
				first = at
			}
			last = at
			continue
		}
		if v.Reason != 0 {
			t.Fatalf("t=%d: unexpected %v", at, v.Reason)
		}
		if off > r.Correction && (first < 0 || at-last > gap) {
			t.Fatalf("t=%d: %d mm off, no DRIFT since t=%d (window %d ms)", at, off, last, gap)
		}
	}
	if first < 0 {
		t.Fatal("no DRIFT at all")
	}
}
