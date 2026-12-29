//go:build shjrange

package main

import (
	"math"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// Helpers of the range recheck bot (test code; the bot is a player's
// client, so it may use floating point where the server never does).

// dodgeMarginMM is how far past the warning's edge the bot steps (a bot
// choice, not a gameplay value).
const dodgeMarginMM = 500

// dodgePoint is where a player at me steps to leave the warning area w:
// me itself when it is already outside, else the shorter of a sidestep
// across the facing (out past the fan's side) and a step straight back
// out past the rim, margin beyond the edge.
func dodgePoint(w combat.Shape, me geom.Pt, margin int64) (geom.Pt, bool) {
	if !w.Contains(me) {
		return me, false
	}
	d := geom.Sub(me, w.Origin)
	r := math.Hypot(float64(d.X), float64(d.Y))
	back := me
	if r > 0 {
		k := (float64(w.Radius+margin) - r) / r
		back = geom.Pt{X: me.X + int64(math.Round(float64(d.X)*k)), Y: me.Y + int64(math.Round(float64(d.Y)*k))}
	} else {
		back = geom.Pt{X: me.X - w.Radius - margin, Y: me.Y}
	}
	best := back
	if w.Kind == combat.ShapeSector {
		fa := float64(w.Facing) / 1000 * math.Pi / 180
		fx, fy := math.Cos(fa), math.Sin(fa)
		along := float64(d.X)*fx + float64(d.Y)*fy
		lat := float64(d.X)*-fy + float64(d.Y)*fx
		side := 1.0
		if lat < 0 {
			side = -1
		}
		half := float64(w.AngleMdeg) / 2000 * math.Pi / 180
		need := side*(math.Max(along, 0)*math.Tan(half)+float64(margin)) - lat
		sidestep := geom.Pt{X: me.X + int64(math.Round(-fy*need)), Y: me.Y + int64(math.Round(fx*need))}
		if geom.Dist2(sidestep, me) < geom.Dist2(back, me) && !w.Contains(sidestep) {
			best = sidestep
		}
	}
	return best, true
}

// approachPoint is where a player at me walks to be within reach of tgt:
// me when already within reach, else the point reach short of tgt on the
// line between them.
func approachPoint(me, tgt geom.Pt, reach int64) geom.Pt {
	d2 := geom.Dist2(me, tgt)
	if d2 <= reach*reach {
		return me
	}
	d := math.Sqrt(float64(d2))
	k := (d - float64(reach)) / d
	return geom.Pt{X: me.X + int64(math.Round(float64(tgt.X-me.X)*k)), Y: me.Y + int64(math.Round(float64(tgt.Y-me.Y)*k))}
}

// nextSkill is the full-rhythm policy of the kill-time sim (timeline
// PolicyFullRhythm): the first bar skill whose cooldown has ended and that
// is not held back after a refusal; "" means the basic attack.
func nextSkill(bar []string, readyAt, heldUntil map[string]int64, now int64) string {
	for _, s := range bar {
		if readyAt[s] <= now && heldUntil[s] <= now {
			return s
		}
	}
	return ""
}

// medianMs is the median, the mean of the middle two (floored) for an
// even count, as P2-A10 reports it (sim medianMillis); 0 for none.
func medianMs(ds []int64) int64 {
	if len(ds) == 0 {
		return 0
	}
	s := slices.Clone(ds)
	slices.Sort(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

func isqrt(v int64) int64 { return int64(math.Sqrt(float64(v))) }
