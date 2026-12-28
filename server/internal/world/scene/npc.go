package scene

import (
	"fmt"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/npc"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Service NPCs (P2-A17; 02_requirements/24 §1, §11): the scene places them
// when it is built, they stand and face, are never targets (hit.Hostile)
// and the views carry them like any entity. Opening an NPC's services and
// the NPC precondition of asset commands read the distances and state
// requirements of npc_service; the scene writes none.

const (
	codeOutOfRange = pb.ErrorCode_ERROR_CODE_WORLD_NPC_OUT_OF_RANGE
	codeNotFound   = pb.ErrorCode_ERROR_CODE_WORLD_TARGET_NOT_FOUND
)

// placeNPCs adds the map's NPCs at their stands.
func (s *Scene) placeNPCs(stands []npc.Stand) error {
	s.npcs = make(map[entity.ID]npc.Stand, len(stands))
	for _, st := range stands {
		e, err := s.ents.Add(entity.Entity{Kind: entity.NPC, Alive: true, Move: move.NewMover(st.Pos, st.FacingMdeg, 0),
			Profile: entity.Profile{NPCID: st.NPC, ArtID: st.Visual}})
		if err != nil {
			return fmt.Errorf("scene: NPC %s: %w", st.NPC, err)
		}
		s.npcs[e.ID] = st
	}
	return nil
}

// npcCommand answers NpcServiceOpen with the menu or an ErrorReply; it
// reports whether cmd was one.
func (s *Scene) npcCommand(t zone.Tick, cmd *port.Command, e *entity.Entity) bool {
	in := cmd.Envelope.GetNpcServiceOpen()
	if in == nil {
		return false
	}
	menu, code := s.npcMenu(e, entity.ID(in.GetNpcEntityId()))
	if code != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		s.reply(t, cmd, e, code)
		return true
	}
	if s.cfg.Downlink != nil && e.Conn != "" {
		req := cmd.Envelope.GetRequestId()
		s.sendLogged(e.Character, e.Conn, req, "NPC service menu not sent", &pb.Envelope{RequestId: req,
			ServerTick: t.Seq, Payload: &pb.Envelope_NpcServiceMenu{NpcServiceMenu: menu}})
	}
	s.tutorialTalk(e, menu.GetNpcId())
	s.escortStart(t, e, entity.ID(in.GetNpcEntityId()))
	return true
}

// npcMenu judges each service of NPC id for player e. Out of every
// service's distance is WORLD_NPC_OUT_OF_RANGE; when every open service in
// reach is held back by a state requirement, the first such code answers
// instead of a menu with nothing usable.
func (s *Scene) npcMenu(e *entity.Entity, id entity.ID) (*pb.NpcServiceMenu, pb.ErrorCode) {
	st, isNPC := s.npcs[id]
	n, there := s.ents.Get(id)
	if !isNPC || !there {
		return nil, codeNotFound
	}
	menu := &pb.NpcServiceMenu{NpcEntityId: uint64(id), NpcId: st.NPC, Quests: npcQuests(e, st.NPC)}
	reached, usable := false, false
	var held pb.ErrorCode
	for _, sv := range st.Services {
		inReach := within(e.Move.Pos(), n.Move.Pos(), sv.Distance)
		entry := &pb.NpcServiceEntry{ServiceId: sv.ID, Type: sv.Type.Proto(), NameKey: sv.NameKey, ErrorTextKey: sv.ErrorKey,
			DistanceMm: uint32(sv.Distance)}
		reached = reached || inReach
		switch code := s.unmet(e, sv.Requires); {
		case !npc.Open(sv.Type):
			entry.ClosedReason = pb.NpcServiceClosedReason_NPC_SERVICE_CLOSED_REASON_NOT_OPEN
		case !inReach:
			entry.ClosedReason, entry.BlockCode = pb.NpcServiceClosedReason_NPC_SERVICE_CLOSED_REASON_BLOCKED, codeOutOfRange
		case code != pb.ErrorCode_ERROR_CODE_UNSPECIFIED:
			entry.ClosedReason, entry.BlockCode = pb.NpcServiceClosedReason_NPC_SERVICE_CLOSED_REASON_BLOCKED, code
			if held == pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
				held = code
			}
		default:
			entry.Open, usable = true, true
		}
		menu.Services = append(menu.Services, entry)
	}
	switch {
	case len(st.Services) > 0 && !reached:
		return nil, codeOutOfRange
	case !usable && held != pb.ErrorCode_ERROR_CODE_UNSPECIFIED:
		return nil, held
	}
	return menu, pb.ErrorCode_ERROR_CODE_UNSPECIFIED
}

// unmet is the error code of the first state requirement player e does
// not meet, in configuration order.
func (s *Scene) unmet(e *entity.Entity, reqs []npc.Requirement) pb.ErrorCode {
	return s.unmetExcept(e, reqs, "")
}

// unmetExcept is unmet with requirement skip left out.
func (s *Scene) unmetExcept(e *entity.Entity, reqs []npc.Requirement, skip npc.Requirement) pb.ErrorCode {
	for _, r := range reqs {
		if r == skip {
			continue
		}
		if code := s.requirement(e, r); code != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
			return code
		}
	}
	return pb.ErrorCode_ERROR_CODE_UNSPECIFIED
}

func (s *Scene) requirement(e *entity.Entity, r npc.Requirement) pb.ErrorCode {
	switch {
	case r == npc.OutOfCombat && s.InCombat(e):
		return pb.ErrorCode_ERROR_CODE_WORLD_IN_COMBAT
	case r == npc.Alive && !e.Alive:
		return pb.ErrorCode_ERROR_CODE_WORLD_ENTITY_DEAD
	case r == npc.NotChanneling && s.channeling(e):
		return pb.ErrorCode_ERROR_CODE_WORLD_CHANNELING
	case r == npc.NoOpenAssetTransaction && s.cfg.Assets != nil && s.cfg.Assets.PendingCount(e.Character) > 0:
		return pb.ErrorCode_ERROR_CODE_ASSET_PENDING
	case r == npc.NotMapTransfer && s.transferring(e):
		return pb.ErrorCode_ERROR_CODE_WORLD_BUSY
	}
	return pb.ErrorCode_ERROR_CODE_UNSPECIFIED
}

// assetPrecheck is the asset gate's world precondition (P2-S04 表“距离某类
// NPC”): a command that needs an NPC must name an NPC of this map that
// offers the service type, within that service's distance. Anything else —
// no NPC named, no such entity, not an NPC, no such service, too far — is
// WORLD_NPC_OUT_OF_RANGE: assets are never handled remotely.
//
// A teleport (P2-A15) first meets the world state precheck (death, combat,
// channel, handoff), then the NPC check, then its route.
func (s *Scene) assetPrecheck(c port.CharacterID, ac *pb.AssetCommand) pb.ErrorCode {
	if code, gear := s.gearPrecheck(c, ac); gear {
		return code
	}
	if code, growth := s.growthPrecheck(c, ac); growth {
		return code
	}
	if code, lo := s.loadoutPrecheck(c, ac); lo {
		return code
	}
	switch ac.GetOperation() {
	case pb.AssetOperation_ASSET_OPERATION_ITEM_USE:
		return s.usePrecheck(c, ac)
	case pb.AssetOperation_ASSET_OPERATION_TELEPORT:
		e, inMap := s.ents.ByCharacter(c)
		if !inMap {
			return codeOutOfRange
		}
		if code := s.teleportState(e); code != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
			return code
		}
		if code := s.npcPrecheck(c, ac); code != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
			return code
		}
		return s.teleportRoute(ac)
	}
	return s.npcPrecheck(c, ac)
}

// npcPrecheck is the “距离某类 NPC” column of the precheck table.
func (s *Scene) npcPrecheck(c port.CharacterID, ac *pb.AssetCommand) pb.ErrorCode {
	id, need, ok := npc.Need(ac)
	if !ok {
		return pb.ErrorCode_ERROR_CODE_UNSPECIFIED
	}
	e, inMap := s.ents.ByCharacter(c)
	st, isNPC := s.npcs[entity.ID(id)]
	n, there := s.ents.Get(entity.ID(id))
	if !inMap || id == 0 || !isNPC || !there {
		return codeOutOfRange
	}
	svc, named := commandServiceID(ac)
	return s.commandService(e, n, st, need, func(sv npc.Service) bool { return !named || sv.ID == svc })
}

// commandNPC is the configured npc_id of the NPC an asset command names
// (ISS-306⑤): the kernel's business events report it, the kernel cannot
// see the map's entities. Empty when the command names no NPC of this map.
func (s *Scene) commandNPC(_ port.CharacterID, ac *pb.AssetCommand) string {
	id, _, ok := npc.Need(ac)
	if !ok {
		return ""
	}
	return s.npcs[entity.ID(id)].NPC
}

// commandServiceID is the service an asset command names itself (named
// false when it names none): a purchase names its shop (P2-B10 他方请求①),
// which must be one of the NPC's own SHOP services — the asset kernel
// cannot see the world, so a shop_id of another NPC would otherwise buy
// remotely. An empty shop_id names no service and matches none.
func commandServiceID(ac *pb.AssetCommand) (id string, named bool) {
	if b, ok := ac.GetBody().(*pb.AssetCommand_ShopBuy); ok {
		return b.ShopBuy.GetShopId(), true
	}
	return "", false
}

// commandService checks an asset command against the stand's services of
// type need that match (commandServiceID) (总指挥 2026-12-08): one within its distance whose state
// requirements e meets lets the command through; services in reach that
// all hold it back answer the first one's state code; none in reach is
// WORLD_NPC_OUT_OF_RANGE. NO_OPEN_ASSET_TRANSACTION applies to opening a
// service only: commands queue behind each other by their pending marks.
func (s *Scene) commandService(e, n *entity.Entity, st npc.Stand, need npc.ServiceType, match func(npc.Service) bool) pb.ErrorCode {
	code := codeOutOfRange
	for _, sv := range st.Services {
		if sv.Type != need || !match(sv) || !within(e.Move.Pos(), n.Move.Pos(), sv.Distance) {
			continue
		}
		c := s.unmetExcept(e, sv.Requires, npc.NoOpenAssetTransaction)
		if c == pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
			return c
		}
		if code == codeOutOfRange {
			code = c
		}
	}
	return code
}

// within reports whether a and b are at most d apart.
func within(a, b geom.Pt, d num.Millimetres) bool {
	return geom.Dist2(a, b) <= int64(d)*int64(d)
}
