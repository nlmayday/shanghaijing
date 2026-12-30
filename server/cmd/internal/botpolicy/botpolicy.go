// Package botpolicy holds the pure helpers of the recheck bots (P2-A10
// ISS-375, P2-F04): the local range recheck (cmd/shj-gameserver, shjrange)
// and the dev host's elite recheck (shj-bot elite) play with the same
// policy. The bots are players' clients, so they may use floating point
// where the server never does.
package botpolicy

import (
	"math"
	"slices"
	"strings"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// DodgeMarginMM is how far past the warning's edge the bot steps (a bot
// choice, not a gameplay value).
const DodgeMarginMM = 500

// DodgePoint is where a player at me steps to leave the warning area w:
// me itself when it is already outside, else the shorter of a sidestep
// across the facing (out past the fan's side) and a step straight back
// out past the rim, margin beyond the edge.
func DodgePoint(w combat.Shape, me geom.Pt, margin int64) (geom.Pt, bool) {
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

// ApproachPoint is where a player at me walks to be within reach of tgt:
// me when already within reach, else the point reach short of tgt on the
// line between them.
func ApproachPoint(me, tgt geom.Pt, reach int64) geom.Pt {
	d2 := geom.Dist2(me, tgt)
	if d2 <= reach*reach {
		return me
	}
	d := math.Sqrt(float64(d2))
	k := (d - float64(reach)) / d
	return geom.Pt{X: me.X + int64(math.Round(float64(tgt.X-me.X)*k)), Y: me.Y + int64(math.Round(float64(tgt.Y-me.Y)*k))}
}

// NextSkill is the full-rhythm policy of the kill-time sim (timeline
// PolicyFullRhythm): the first bar skill whose cooldown has ended and that
// is not held back after a refusal; "" means the basic attack.
func NextSkill(bar []string, readyAt, heldUntil map[string]int64, now int64) string {
	for _, s := range bar {
		if readyAt[s] <= now && heldUntil[s] <= now {
			return s
		}
	}
	return ""
}

// MedianMs is the median, the mean of the middle two (floored) for an
// even count, as P2-A10 reports it (sim medianMillis); 0 for none.
func MedianMs(ds []int64) int64 {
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

// Isqrt is the integer square root (floored through float64).
func Isqrt(v int64) int64 { return int64(math.Sqrt(float64(v))) }

// AngleTo is the facing from a to b in millidegrees (0 = +x, counter-
// clockwise, as the protocol's Direction).
func AngleTo(a, b geom.Pt) uint32 {
	deg := math.Atan2(float64(b.Y-a.Y), float64(b.X-a.X)) * 180 / math.Pi
	if deg < 0 {
		deg += 360
	}
	return uint32(math.Round(deg*1000)) % 360_000
}

// ShapeOf is a warning as the hit test reads it.
func ShapeOf(w *pb.WarningShape) combat.Shape {
	kind := strings.TrimPrefix(w.GetKind().String(), "SHAPE_KIND_")
	return combat.Shape{Kind: kind, Origin: geom.Pt{X: int64(w.GetOrigin().GetXMm()), Y: int64(w.GetOrigin().GetYMm())},
		Facing: w.GetFacing().GetAngleMdeg(), Radius: int64(w.GetRadiusMm()), Length: int64(w.GetLengthMm()),
		Width: int64(w.GetWidthMm()), AngleMdeg: w.GetAngleMdeg()}
}
