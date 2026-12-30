package scene

import (
	"slices"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/world/attrs"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/npc"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Realm growth on the map loop (P2-B09; docs/architecture/combat-and-items.md
// §3 rule A1). Cultivation and breakthroughs commit outside the loop (the
// kill settlement, the REALM_BREAKTHROUGH asset command); once one this
// loop knows of committed, the loop asks the world to read the
// character's progress (GrowthConfig.Reload, outside the loop) and the
// answer comes back through ProgressLoaded. Progress carries the
// character_progress version: only a newer one is applied, so the same
// snapshot delivered twice changes nothing. A new node replaces the realm
// provider and the anchors, recomputes the panel at once (whole, never
// += or -=), pushes one AttributesSync and SelfSkillsChanged (unlocks), and
// tells the player RealmNodeChanged. A cultivation grant tells it
// CultivationChanged with the current state. Death changes none of it.

// GrowthConfig wires the realm growth of a scene.
type GrowthConfig struct {
	// Realm and Base build the realm provider at a new node.
	Realm realm.Params
	Base  attrs.Base
	// Unlocks are realm_nodes.unlock_ids by class (skills.class_owner) and
	// node: RealmNodeChanged.unlock_ids and next_unlock_ids carry only the
	// player's class.
	Unlocks map[build.ClassID]map[build.Node][]string
	// Reload receives the character whose committed growth change needs
	// its progress read, on the loop (it must not block); nil reads nothing.
	Reload func(port.CharacterID, GrowthCause)
}

// GrowthCause is why a progress is read: the cultivation a committed kill
// settlement posted (with its root event and source class), or nothing
// (a breakthrough). Cultivation is what reached the character (the
// committed entry's amount, P2-B09c); Capped: a boundary or the last node
// cut part or all of the grant (offered_amount > amount).
type GrowthCause struct {
	Cultivation int64
	Capped      bool
	RootEventID string
	SourceClass pb.SourceClass
}

// NextUnlocks are the unlocks of class at the node after node (a copy;
// nil on the last node).
func NextUnlocks(u map[build.ClassID]map[build.Node][]string, class build.ClassID, node build.Node) []string {
	return slices.Clone(u[class][node+1])
}

// breakthroughRequires are the states a breakthrough needs (P2-B09b,
// ISS-308: 总指挥裁决，待设计复核): alive and out of combat, checked through
// the NPC services' state requirements so the codes are theirs
// (WORLD_ENTITY_DEAD, WORLD_IN_COMBAT), in this order.
var breakthroughRequires = []npc.Requirement{npc.Alive, npc.OutOfCombat}

// growthPrecheck is the world precondition of REALM_BREAKTHROUGH (handled
// true); other commands are not its (handled false).
func (s *Scene) growthPrecheck(c port.CharacterID, ac *pb.AssetCommand) (pb.ErrorCode, bool) {
	if ac.GetOperation() != pb.AssetOperation_ASSET_OPERATION_REALM_BREAKTHROUGH {
		return pb.ErrorCode_ERROR_CODE_UNSPECIFIED, false
	}
	e, inMap := s.ents.ByCharacter(c)
	if !inMap {
		return codeOutOfRange, true
	}
	return s.unmet(e, breakthroughRequires), true
}

// growthReload asks for c's progress.
func (s *Scene) growthReload(c port.CharacterID, why GrowthCause) {
	if s.cfg.Growth != nil && s.cfg.Growth.Reload != nil {
		s.cfg.Growth.Reload(c, why)
	}
}

// growthCommitted asks for the progress after a committed breakthrough
// and reports whether ac was one.
func (s *Scene) growthCommitted(c port.CharacterID, ac *pb.AssetCommand) bool {
	if ac.GetOperation() != pb.AssetOperation_ASSET_OPERATION_REALM_BREAKTHROUGH {
		return false
	}
	s.growthReload(c, GrowthCause{})
	return true
}

// ProgressLoaded applies a character's progress read from the database
// when it is newer than the one the loop holds, then tells the player the
// cultivation the cause posted. A failed read or a character no longer
// here change nothing.
func (s *Scene) ProgressLoaded(t zone.Tick, c port.CharacterID, p port.Progress, why GrowthCause, err error) {
	s.begin(t)
	e, ok := s.ents.ByCharacter(c)
	if !ok || err != nil || s.cfg.Growth == nil || p.Node < 1 {
		return
	}
	held := e.Skills.Progress
	if !e.Skills.ProgressLoaded || p.Version > held.Version {
		from := e.Skills.Node
		e.Skills.Progress, e.Skills.ProgressLoaded = p, true
		if p.Node != from {
			s.moveNode(t, e, from, p.Node)
		}
	}
	// A grant a cap cut wholly still tells the player (delta 0, capped):
	// the cultivation is full (P2-B09c, 总指挥 2026-12-15).
	if why.Cultivation > 0 || why.Capped {
		msg := &pb.CultivationChanged{State: wsync.Cultivation(e), Delta: why.Cultivation, SourceClass: why.SourceClass,
			RootEventId: why.RootEventID, Capped: why.Capped}
		s.Emit(t, wsync.Event{Subject: e.ID, Private: true,
			Msg: &pb.WorldEvent{Event: &pb.WorldEvent_CultivationChanged{CultivationChanged: msg}}})
	}
}

// moveNode puts e at node: the realm provider and anchors of the node,
// the panel recomputed now (AttributesSync), the skill view rebuilt
// (unlocks) and RealmNodeChanged to the player.
func (s *Scene) moveNode(t zone.Tick, e *entity.Entity, from, to build.Node) {
	g := s.cfg.Growth
	an, err := realm.Anchors(g.Realm, to)
	if err != nil {
		s.attrErrs++
		return
	}
	e.Skills.Node = to
	var unlocks []string
	own := g.Unlocks[e.Skills.Class]
	for n := from + 1; n <= to; n++ {
		unlocks = append(unlocks, own[n]...)
	}
	e.Skills.NextUnlocks = NextUnlocks(g.Unlocks, e.Skills.Class, to)
	// RealmNodeChanged goes out before the node's AttributesSync: the client
	// keeps the panel it holds when the node event arrives as the "before"
	// of the node-up notice (C16 step 9).
	msg := &pb.RealmNodeChanged{FromNode: uint32(from), ToNode: uint32(to), UnlockIds: unlocks,
		NameKey: e.Skills.Progress.NameKey, State: wsync.Cultivation(e)}
	s.Emit(t, wsync.Event{Subject: e.ID, Private: true,
		Msg: &pb.WorldEvent{Event: &pb.WorldEvent_RealmNodeChanged{RealmNodeChanged: msg}}})
	e.Attrs.Put(attrs.Realm{Params: g.Realm, Node: to, Class: e.Skills.Class, Base: g.Base})
	e.Attrs.SetAnchors(an)
	s.refreshNow(t, e)
	s.skillsChanged(t, e)
}
