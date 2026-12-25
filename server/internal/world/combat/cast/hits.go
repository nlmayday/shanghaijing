package cast

import (
	"slices"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/hit"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// inside lists the legal targets of e inside warn now, in the stable order
// (distance, entity ID), at most limit (0 = all): hostile to e, alive, not
// standing in a safe zone (09 §3.1: attacks entering a safe zone fail).
// The slice is reused by the next call.
func (m *Machine) inside(w World, e *entity.Entity, warn *pb.WarningShape, limit int) []hit.Cand {
	return m.insideFor(w, e, warn, entity.ID(warn.TargetEntityId), limit)
}

// insideFor is inside with the single-target shape's target given.
func (m *Machine) insideFor(w World, e *entity.Entity, warn *pb.WarningShape, target entity.ID, limit int) []hit.Cand {
	m.cands = m.cands[:0]
	for _, o := range w.All() {
		if hit.Hostile(e, o) && !w.InSafeZone(o.Move.Pos()) {
			m.cands = append(m.cands, hit.Cand{ID: o.ID, Pos: o.Move.Pos()})
		}
	}
	m.picks = hit.Select(hit.ShapeOf(warn), target, m.cands, limit, m.picks)
	return m.picks
}

// singleTarget is the target a cast's single-target shape takes: the
// aimed entity, or, for a directional dash aimed at no one, the enemy
// that stopped the dash (DEC-2026-143; 0: a legal miss).
func singleTarget(c *entity.Casting, warn *pb.WarningShape) entity.ID {
	if t := entity.ID(warn.TargetEntityId); t != 0 || !c.Dash {
		return t
	}
	return c.DashStop
}

// commitHits judges the cast's hits at the commit point with exactly its
// warning shape on the positions of now (P1-A10; a displacement skill
// that landed elsewhere than predicted judges at its actual landing,
// DEC-2026-140②), records them on the cast and returns the watched
// targets that left the warning.
func (m *Machine) commitHits(w World, e *entity.Entity) []entity.ID {
	c := &e.Cast
	warn := judged(c)
	if warn == nil {
		return nil
	}
	limit := c.Contract.MaxTargets
	if warn.Kind == pb.ShapeKind_SHAPE_KIND_SINGLE {
		limit = 1
	}
	target := singleTarget(c, warn)
	for _, p := range m.insideFor(w, e, warn, target, limit) {
		c.Hits = append(c.Hits, p.ID)
	}
	if c.NWatched == 0 {
		return nil
	}
	in := m.insideFor(w, e, warn, target, 0)
	var dodged []entity.ID
	for _, id := range c.WatchedIDs() {
		if !slices.ContainsFunc(in, func(p hit.Cand) bool { return p.ID == id }) {
			if t, ok := w.Entity(id); ok && t.Alive {
				dodged = append(dodged, id)
			}
		}
	}
	return dodged
}
