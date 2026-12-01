package combat

import (
	"cmp"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// Simultaneous displacements (ISS-177, DEC-2026-154①), shared by the
// timeline kernel and the world runtime: every displacement committed in
// the same step has its landing computed on the state before any of them
// moved; SettleDashes then settles the conflicting ones by a rule that does
// not look at sides or entity IDs, and the caller applies the landings
// together.

// Dash is one displacement taking effect together with others: From→To is
// its landing on the state before any of them moved (Land already
// applied); Key is its seed-derived order, which the caller derives from
// the run's or the cast's seed.
type Dash struct {
	From, To geom.Pt
	Key      uint64
}

// DashOrderTag tags the RNG_COMBAT stream a Dash key is drawn from.
const DashOrderTag = "dash_order"

// SettleDashes returns the landings of ds, in input order. apart(i, j) is
// the clearance the paths of i and j must keep: a body radius when they
// block each other (enemies, as DEC-2026-141① stops a dash only at an
// enemy), 0 when they pass through each other (allies). Two displacements
// conflict when their paths come closer than that (the landings overlap,
// or one runs through the other). They are taken longest first, then by
// lower Key, then input order (only for equal keys); each keeps its landing
// unless it conflicts with one taken before it, and then stops at the
// farthest point of its own path that keeps clear of every such path (From
// when none), walked back to standable ground on g by Land (g may be nil).
// A displacement that does not move never conflicts.
func SettleDashes(ds []Dash, apart func(i, j int) int64, g Ground) []geom.Pt {
	out := make([]geom.Pt, len(ds))
	order := make([]int, len(ds))
	for i, d := range ds {
		out[i], order[i] = d.To, i
	}
	if len(ds) < 2 {
		return out
	}
	slices.SortStableFunc(order, func(i, j int) int {
		if c := cmp.Compare(geom.Dist2(ds[j].From, ds[j].To), geom.Dist2(ds[i].From, ds[i].To)); c != 0 {
			return c
		}
		return cmp.Compare(ds[i].Key, ds[j].Key)
	})
	taken := make([]int, 0, len(ds))
	for _, i := range order {
		free := func(p geom.Pt) bool {
			for _, k := range taken {
				if r := apart(i, k); r > 0 && !geom.SegSegDistAtLeast(ds[i].From, p, ds[k].From, out[k], r) {
					return false
				}
			}
			return true
		}
		if ds[i].From != ds[i].To && !free(ds[i].To) {
			out[i] = cut(ds[i], free, g)
		}
		if out[i] != ds[i].From {
			taken = append(taken, i)
		}
	}
	return out
}

// cut is the farthest point of d's path, in whole millimetres, whose
// prefix is free (a free prefix implies every shorter one is), walked
// back to standable ground on g.
func cut(d Dash, free func(geom.Pt) bool, g Ground) geom.Pt {
	n := Isqrt(geom.Dist2(d.From, d.To))
	at := func(l int64) geom.Pt {
		return geom.Pt{X: d.From.X + (d.To.X-d.From.X)*l/n, Y: d.From.Y + (d.To.Y-d.From.Y)*l/n}
	}
	lo, hi := int64(0), n // at(lo) is clear, the full path is not
	for hi-lo > 1 {
		mid := lo + (hi-lo)/2
		if free(at(mid)) {
			lo = mid
		} else {
			hi = mid
		}
	}
	p := at(lo)
	if lo == 0 || g == nil {
		return p
	}
	return Land(g, d.From, p)
}
