package world

import (
	"context"
	"fmt"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/world/attrs"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// The GM workshop's equipment part (P2-D09): the GM equips a test
// character's piece through the asset kernel outside every map loop, then
// asks the world for the gear and the panel. Both calls block the GM
// handler (never a loop) until the loop answered; neither is on a player
// path.

// GearPanel answers character c's effective panel (the combat layer, as
// AttributesSync carries it). In a map, it is read on c's loop (statuses,
// manual passives and GM overrides included) and inWorld is true. In no
// map, it is recomputed from c's stored node and worn gear with the
// aggregator the loops use, over the providers a join puts on (the realm
// body of class and the worn pieces); statuses, manual passives and GM
// overrides live only in a loop and are not part of it.
func (s *Service) GearPanel(ctx context.Context, c port.CharacterID, class build.ClassID) ([]*pb.StatEntry, bool, error) {
	if in := s.presentIn(c); in != nil {
		type out struct {
			stats []*pb.StatEntry
			ok    bool
		}
		got, err := onLoop(ctx, in.z, func(zone.Tick) out {
			e, ok := in.sc.Entities().ByCharacter(c)
			if !ok {
				return out{}
			}
			return out{statEntries(e.Stats), true}
		})
		if err != nil {
			return nil, true, err
		}
		if got.ok {
			return got.stats, true, nil
		}
	}
	stats, err := s.storedPanel(ctx, c, class)
	return stats, false, err
}

// ReloadGear reads character c's gear now and applies it on c's loop
// before it returns (a GM equip committed outside every loop): the panel
// is recomputed and AttributesSync goes out as after a player's own equip.
// A character in no map is (false, nil): it reads its gear on its next
// join.
func (s *Service) ReloadGear(ctx context.Context, c port.CharacterID) (bool, error) {
	in := s.presentIn(c)
	if in == nil {
		return false, nil
	}
	g, err := s.equipment().Gear(ctx, c)
	if err != nil {
		return false, port.Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "load gear of %d: %v", c, err)
	}
	if _, err := onLoop(ctx, in.z, func(t zone.Tick) bool { in.sc.GearLoaded(t, c, g, nil); return true }); err != nil {
		return false, err
	}
	return true, nil
}

// presentIn is the instance character c is on, or nil.
func (s *Service) presentIn(c port.CharacterID) *instance {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.present[c]; p != nil {
		return p.in
	}
	return nil
}

// storedPanel aggregates the panel a join would build from c's stored node
// (the runtime's initial node when none is stored) and worn gear.
func (s *Service) storedPanel(ctx context.Context, c port.CharacterID, class build.ClassID) ([]*pb.StatEntry, error) {
	rt := s.deps.Runtime
	if rt == nil {
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "no world runtime")
	}
	p, err := s.growth().Progress(ctx, c)
	if err != nil {
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "load progress of %d: %v", c, err)
	}
	g, err := s.equipment().Gear(ctx, c)
	if err != nil {
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "load gear of %d: %v", c, err)
	}
	node := rt.node
	if p.Node >= 1 {
		node = p.Node
	}
	an, err := realm.Anchors(rt.bundle.Realm.Params, node)
	if err != nil {
		return nil, fmt.Errorf("world: stored panel of %d: %w", c, err)
	}
	ag, err := attrs.New(rt.bundle.Attr.Params)
	if err != nil {
		return nil, fmt.Errorf("world: stored panel of %d: %w", c, err)
	}
	e := entity.Entity{Kind: entity.Player, Character: c}
	e.Attrs.SetAnchors(an)
	e.Attrs.Put(attrs.Realm{Params: rt.bundle.Realm.Params, Node: node, Class: class, Base: rt.base})
	attrs.PutGear(&e, rt.bundle.Item.Params, g)
	if _, err := ag.Refresh(&e); err != nil {
		return nil, fmt.Errorf("world: stored panel of %d: %w", c, err)
	}
	return statEntries(e.Stats), nil
}

// statEntries lists every stat of s in attr.AllStats order.
func statEntries(s attr.Snapshot) []*pb.StatEntry {
	ids := attr.AllStats()
	out := make([]*pb.StatEntry, 0, len(ids))
	for i, id := range ids {
		out = append(out, &pb.StatEntry{StatId: string(id), Value: s.Values[i]})
	}
	return out
}
