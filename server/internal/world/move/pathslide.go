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
// client predictor walk) ends within r.Slide.Tolerance of b. A Slide step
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
	allowed := ceilSqrt(geom.Dist2(p, to)) + r.Slide.Detour*umPerMM
	lo, hi := nearBox(p, to)
	pad := r.Slide.Detour + 1
	g.walls = w.WallsNear(geom.Pt{X: lo.X - pad, Y: lo.Y - pad}, geom.Pt{X: hi.X + pad, Y: hi.Y + pad}, g.walls[:0])
	travelled := int64(0)
	for i := 0; i < r.Slide.Steps && geom.Dist2(p, to) > tol*tol; i++ {
		next := geom.Slide(p, to, terr.Size(), g.walls)
		if next == p {
			break
		}
		travelled += ceilSqrt(geom.Dist2(p, next))
		if travelled > allowed {
			return false
		}
		p = next
	}
	return geom.Dist2(p, to) <= tol*tol
}
