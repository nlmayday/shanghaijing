package ground

import (
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// Show is how drops are shown: the view radii (world_runtime.aoi_*, mm,
// the same as entities), the high value warning lead (LOOT-GROUND-V1) and
// the runtime entity of an owner character on this map (0 when not here).
type Show struct {
	Enter, Leave  int64
	WarningLeadMs int64
	OwnerEntity   func(character int64) uint64
}

// Viewer is a player that sees drops.
type Viewer struct {
	Entity    uint64
	Character int64
	Pos       geom.Pt
}

// Sink receives what a viewer is sent (the scene turns them into world
// events for that player only).
type Sink interface {
	Upsert(v Viewer, m *pb.GroundDrop)
	Removed(v Viewer, m *pb.GroundDropRemoved)
}

// Views is what each player has been shown.
type Views struct {
	show Show
	seen map[uint64]map[int64]struct{}
	gens map[uint64]uint64
	gen  uint64
}

// NewViews returns views with nobody shown anything.
func NewViews(show Show) *Views {
	return &Views{show: show, seen: map[uint64]map[int64]struct{}{}, gens: map[uint64]uint64{}}
}

// Update sends this tick's drop news: removals to those who saw the drop,
// changes to those who see it, and each viewer's view range enters
// (upsert) and leaves (removal OUT_OF_RANGE, with the hysteresis of the
// leave radius). Viewers not listed are forgotten.
func (v *Views) Update(t *Table, viewers []Viewer, changed []int64, removed []Removed, s Sink) {
	v.gen++
	for _, vw := range viewers {
		v.gens[vw.Entity] = v.gen
		seen := v.set(vw.Entity)
		for _, r := range removed {
			if _, ok := seen[r.ID]; ok {
				delete(seen, r.ID)
				s.Removed(vw, &pb.GroundDropRemoved{DropId: idString(r.ID), Reason: r.Reason})
			}
		}
		for _, id := range changed {
			if _, ok := seen[id]; ok {
				if d, live := t.Get(id); live {
					s.Upsert(vw, v.message(d, vw))
				}
			}
		}
		v.scan(t, vw, seen, s)
	}
	for id, g := range v.gens {
		if g != v.gen {
			delete(v.gens, id)
			delete(v.seen, id)
		}
	}
}

func (v *Views) scan(t *Table, vw Viewer, seen map[int64]struct{}, s Sink) {
	enter2, leave2 := v.show.Enter*v.show.Enter, v.show.Leave*v.show.Leave
	t.Each(func(d *Drop) {
		d2 := dist2(vw.Pos, d.Pos)
		_, was := seen[d.ID]
		switch {
		case was && d2 > leave2:
			delete(seen, d.ID)
			s.Removed(vw, &pb.GroundDropRemoved{DropId: idString(d.ID),
				Reason: pb.GroundDropRemoveReason_GROUND_DROP_REMOVE_REASON_OUT_OF_RANGE})
		case !was && d2 <= enter2:
			seen[d.ID] = struct{}{}
			s.Upsert(vw, v.message(d, vw))
		}
	})
}

// Snapshot lists the drops viewer sees now (WorldSnapshot.ground_drops)
// and records them as what it has been shown.
func (v *Views) Snapshot(t *Table, vw Viewer) []*pb.GroundDrop {
	seen := map[int64]struct{}{}
	v.seen[vw.Entity], v.gens[vw.Entity] = seen, v.gen
	enter2 := v.show.Enter * v.show.Enter
	var out []*pb.GroundDrop
	t.Each(func(d *Drop) {
		if dist2(vw.Pos, d.Pos) <= enter2 {
			seen[d.ID] = struct{}{}
			out = append(out, v.message(d, vw))
		}
	})
	return out
}

func (v *Views) set(viewer uint64) map[int64]struct{} {
	s := v.seen[viewer]
	if s == nil {
		s = map[int64]struct{}{}
		v.seen[viewer] = s
	}
	return s
}

// message is the GroundDrop of d as viewer sees it (owned_by_you is per
// viewer; the owner is named by its runtime entity, DEC-2026-160①).
func (v *Views) message(d *Drop, vw Viewer) *pb.GroundDrop {
	m := &pb.GroundDrop{DropId: idString(d.ID), Kind: d.Kind, TemplateId: d.TemplateID, NameKey: d.NameKey,
		QualityId: d.QualityID, Position: &pb.Vec2{XMm: int32(d.Pos.X), YMm: int32(d.Pos.Y)},
		ProtectedUntilUnixMs: d.ProtectedUntil, ExpiresAtUnixMs: d.ExpiresAt, State: stateOf(d.State),
		Amount: d.Amount, Bound: d.Bound, SourceEntityId: d.SourceEntity, HighValue: d.HighValue,
		Owner: v.owner(d.Owner), IconAssetId: d.IconAssetID}
	m.OwnedByYou = d.Owner.Kind == lootplan.OwnerCharacter && d.Owner.CharacterID == vw.Character
	if d.HighValue {
		m.ExpiryWarningLeadMs = uint32(v.show.WarningLeadMs)
	}
	return m
}

func (v *Views) owner(o lootplan.Owner) *pb.GroundDropOwner {
	switch o.Kind {
	case lootplan.OwnerCharacter:
		var ent uint64
		if v.show.OwnerEntity != nil {
			ent = v.show.OwnerEntity(o.CharacterID)
		}
		return &pb.GroundDropOwner{Kind: pb.GroundDropOwnerKind_GROUND_DROP_OWNER_KIND_ENTITY, EntityId: ent}
	case lootplan.OwnerParty:
		return &pb.GroundDropOwner{Kind: pb.GroundDropOwnerKind_GROUND_DROP_OWNER_KIND_PARTY, PartyId: idString(o.PartyID)}
	}
	return &pb.GroundDropOwner{Kind: pb.GroundDropOwnerKind_GROUND_DROP_OWNER_KIND_NONE}
}

func stateOf(s lootplan.DropState) pb.GroundDropState {
	if s == lootplan.StateProtected {
		return pb.GroundDropState_GROUND_DROP_STATE_PROTECTED
	}
	return pb.GroundDropState_GROUND_DROP_STATE_PUBLIC
}

func dist2(a, b geom.Pt) int64 {
	dx, dy := a.X-b.X, a.Y-b.Y
	return dx*dx + dy*dy
}

func idString(id int64) string { return strconv.FormatInt(id, 10) }
