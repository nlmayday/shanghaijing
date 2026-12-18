package move

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// pathReason checks a claimed segment against the map after the budget
// (05_technology/01 §8.1 “路径”, P1-A05): a claim outside the map is
// OUT_OF_BOUNDS; one inside a blocker, or reached by the wall-slide rule
// from neither the previous claim nor the nearest authoritative point, is
// BLOCKED. limit (mm, the bucket's cap) bounds how far the nearest point
// may lie: the budget already bounds the claim segment.
//
// Judged by the slide (总指挥 2026-12-18), not by the straight line: two
// claims hugging a wall on either side of a convex corner are joined by a
// chord that cuts the corner, and with the server a little behind, the
// chord from its nearest point cuts it too; a straight-line test then
// snapped a legitimate slide (diag-drift, w01 (19.9, 82.5) m).
func (g *Guard) pathReason(r *GuardRules, terr Terrain, from, near, rep geom.Pt, limit int64) pb.CorrectionReason {
	if terr == nil {
		return 0
	}
	size := terr.Size()
	switch {
	case rep.X < 0 || rep.Y < 0 || rep.X > size.X || rep.Y > size.Y:
		return pb.CorrectionReason_CORRECTION_REASON_OUT_OF_BOUNDS
	case !terr.Standable(rep):
		return pb.CorrectionReason_CORRECTION_REASON_BLOCKED
	case g.reaches(r, terr, from, rep):
		return 0
	case near != from && geom.Dist2(near, rep) <= limit*limit && g.reaches(r, terr, near, rep):
		return 0
	}
	return pb.CorrectionReason_CORRECTION_REASON_BLOCKED
}

// reaches reports whether a walker sliding from a toward b (whole mm) by
// the wall-slide rule (geom.Slide on the blocker edges, as Mover and the
// client predictor walk) ends within r.Slide.Tolerance of b, and the last
// hop from there to b touches no edge (a wall thinner than the tolerance,
// or an acute tip, would otherwise be crossed in that hop). A Slide step
// stops at a convex corner, so up to r.Slide.Steps steps toward b are
// taken; each only ever moves toward b, and the slide may be no more than
// r.Slide.Detour longer than the straight line: a claim reachable only
// round a wall's end is not reached. A Terrain without edge geometry
// judges the straight line instead.
func (g *Guard) reaches(r *GuardRules, terr Terrain, a, b geom.Pt) bool {
	w, ok := terr.(Walls)
	if !ok {
		return !terr.SegmentBlocked(a, b)
	}
	p, to := geom.Pt{X: a.X * umPerMM, Y: a.Y * umPerMM}, geom.Pt{X: b.X * umPerMM, Y: b.Y * umPerMM}
	tol := r.Slide.Tolerance * umPerMM
	chord := ceilSqrt(geom.Dist2(p, to))
	allowed := chord + r.Slide.Detour*umPerMM
	lo, hi := slideBox(a, allowed+tol)
	g.walls = w.WallsNear(lo, hi, g.walls[:0])
	travelled := int64(0)
	for i := 0; i < r.Slide.Steps && geom.Dist2(p, to) > tol*tol; i++ {
		next := geom.Slide(p, to, terr.Size(), g.walls)
		if next == p {
			break
		}
		travelled += ceilSqrt(geom.Dist2(p, next))
		// What is left to go is at least |next − to| − tol: beyond the
		// allowance the claim cannot be reached (and the walker would
		// leave the box the walls were taken from).
		if travelled+ceilSqrt(geom.Dist2(next, to)) > allowed+tol {
			return false
		}
		p = next
	}
	return geom.Dist2(p, to) <= tol*tol && !g.hopBlocked(geom.ToMM(p, umPerMM), b)
}

// hopBlocked reports whether the segment a–b (mm) touches a wall in the
// scratch.
func (g *Guard) hopBlocked(a, b geom.Pt) bool {
	for _, e := range g.walls {
		if geom.SegmentsTouch(a, b, e.A, e.B) {
			return true
		}
	}
	return false
}

// slideBox is the box (mm) of every point a slide from a toward b can
// pass before reaches gives up, for the WallsNear query. limit is S (µm,
// the allowed length plus the tolerance). One Slide step from p never
// travels further than |p − b| in all (each projection only shortens what
// is left), and reaches stops as soon as the length so far plus what is
// left exceeds S, so every point passed is within S of a: the square of
// half side S round a, plus the skin (SlideSkin/SlideUnit mm round each
// edge) and rounding. Not the box of a–b padded: a step turning along a
// wall leaves that box (nearBox's note: w01's inner corner (18.9, 79.4) m),
// and a wall missing from the scratch is walked through. Euclidean rather
// than nearBox's |Δx| + |Δy|, so up to √2 tighter on a diagonal. Dense
// blockers can still give more edges than wallsCap: the scratch then
// grows once and is kept (Init reuses it), so later checks allocate
// nothing.
func slideBox(a geom.Pt, limit int64) (geom.Pt, geom.Pt) {
	const margin = geom.SlideSkin/geom.SlideUnit + 2
	pad := (limit+umPerMM-1)/umPerMM + margin
	return geom.Pt{X: a.X - pad, Y: a.Y - pad}, geom.Pt{X: a.X + pad, Y: a.Y + pad}
}
