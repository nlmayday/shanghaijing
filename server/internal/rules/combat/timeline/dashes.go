package timeline

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Displacements of one step (ISS-177, DEC-2026-154①): every displacement
// committed in the step lands on the positions before any of them moved
// (the enemy that stops it included), conflicting landings are settled by
// combat.SettleDashes — the longer first, then the seed-derived order, not
// the ID or the side — every commit of the step judges its hits on those
// positions, and the casters move together after the last commit.

// dashPlan is a displacement settled for this step's commit.
type dashPlan struct {
	from, land geom.Pt
	stop       *unit // the enemy that stopped it (DEC-2026-143); nil when cut short
}

// planDashes settles the displacements committing at t (Space only).
func (r *runState) planDashes(commits []due, t num.Millis) {
	if r.sp == nil {
		return
	}
	var plans []*dashPlan
	var owners []*unit
	var ds []combat.Dash
	for _, d := range commits {
		if d.cs.aim == nil || d.cs.c.Movement == "" {
			continue
		}
		land, stop := r.landing(d.u, d.cs)
		p := &dashPlan{from: d.u.pos, land: land, stop: stop}
		d.cs.dash = p
		plans, owners = append(plans, p), append(owners, d.u)
		ds = append(ds, combat.Dash{From: p.from, To: land, Key: r.dashKey(d.u, t)})
	}
	if len(ds) < 2 {
		return
	}
	apart := func(i, j int) int64 {
		if owners[i].c.Side == owners[j].c.Side {
			return 0 // allies pass through each other, as they walk
		}
		return r.sp.radius
	}
	for i, land := range combat.SettleDashes(ds, apart, r.sp) {
		if land != plans[i].land {
			plans[i].land, plans[i].stop = land, nil // a simultaneous dash stopped it short
		}
	}
}

// dashKey is u's seed-derived place in the order of the displacements of
// the step at t: the RNG_COMBAT stream of the run's seed, the step's time
// and the combatant (its draw, not its ID's sort order, decides).
func (r *runState) dashKey(u *unit, t num.Millis) uint64 {
	return r.s.Combat(r.sc.Seed, uint64(t), combat.DashOrderTag+"/"+u.c.ID).Uint64()
}

// landDashes moves the casters of the step's displacements to their
// landings, after every commit of the step has judged.
func (r *runState) landDashes(commits []due) {
	for _, d := range commits {
		if p := d.cs.dash; p != nil {
			d.u.pos, d.cs.dash = p.land, nil
		}
	}
}
