package main

import (
	"math"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// terrain is the map judgement the bot needs: the server's edge-table rule
// (mapdata.Map.SegmentBlocked), the same one the client predicts with.
type terrain interface {
	SegmentBlocked(a, b geom.Pt) bool
}

// simplifyPath straightens then drops collinear points, as the client does
// before submitting a click-to-move path (DEC-2026-129 补充,
// web/src/world/predict/path-simplify.ts).
func simplifyPath(m terrain, from geom.Pt, waypoints []geom.Pt, eps int64) []geom.Pt {
	if len(waypoints) == 0 {
		return nil
	}
	return dropCollinear(from, straighten(m, from, waypoints), eps)
}

func straighten(m terrain, from geom.Pt, p []geom.Pt) []geom.Pt {
	var out []geom.Pt
	anchor := from
	for i := 0; i < len(p); {
		j := i
		for k := len(p) - 1; k > i; k-- {
			if !m.SegmentBlocked(anchor, p[k]) {
				j = k
				break
			}
		}
		anchor = p[j]
		out = append(out, anchor)
		i = j + 1
	}
	return out
}

// dropCollinear removes points that lie on the line between their
// neighbours (within eps mm) and strictly between them.
func dropCollinear(from geom.Pt, p []geom.Pt, eps int64) []geom.Pt {
	var out []geom.Pt
	for i, q := range p {
		prev := from
		if len(out) > 0 {
			prev = out[len(out)-1]
		}
		if i+1 < len(p) && collinearBetween(prev, q, p[i+1], eps) {
			continue
		}
		out = append(out, q)
	}
	return out
}

func collinearBetween(a, b, c geom.Pt, eps int64) bool {
	acx, acy := float64(c.X-a.X), float64(c.Y-a.Y)
	l := math.Hypot(acx, acy)
	if l == 0 {
		return false
	}
	bx, by := float64(b.X-a.X), float64(b.Y-a.Y)
	cross := math.Abs(acx*by - acy*bx)
	along := (acx*bx + acy*by) / l
	return cross/l <= float64(eps) && along > 0 && along < l
}

// segments splits a path into intents of at most max points (DEC-2026-129);
// max 0 means the server set no limit.
func segments(p []geom.Pt, max int) [][]geom.Pt {
	if len(p) == 0 {
		return nil
	}
	if max <= 0 {
		return [][]geom.Pt{p}
	}
	var out [][]geom.Pt
	for len(p) > max {
		out = append(out, p[:max])
		p = p[max:]
	}
	return append(out, p)
}

func dist(a, b geom.Pt) int64 {
	return int64(math.Round(math.Hypot(float64(b.X-a.X), float64(b.Y-a.Y))))
}

// walkAlong is the position after travelling d mm from from along path,
// and whether the end was reached.
func walkAlong(from geom.Pt, path []geom.Pt, d int64) (geom.Pt, bool) {
	at := from
	for _, w := range path {
		l := dist(at, w)
		if d < l {
			f := float64(d) / float64(l)
			return geom.Pt{X: at.X + int64(math.Round(float64(w.X-at.X)*f)),
				Y: at.Y + int64(math.Round(float64(w.Y-at.Y)*f))}, false
		}
		d -= l
		at = w
	}
	return at, true
}

// facing is the direction from → to in millidegrees, 0 = +x, CCW.
func facing(from, to geom.Pt) uint32 {
	a := math.Atan2(float64(to.Y-from.Y), float64(to.X-from.X)) * 180000 / math.Pi
	if a < 0 {
		a += 360000
	}
	v := uint32(math.Round(a))
	if v >= 360000 {
		v -= 360000
	}
	return v
}
