package scene

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Interaction points (P2-S07e, ISS-333①; 02_requirements/14 §5 交互：完成
// 服务端交互引导). The points are the map's INTERACT markers; the client
// names one (InteractRequest) and the loop judges it: the point exists on
// this map, is enabled, the player is alive and inside its radius
// (boundary included), and an unfinished objective of the player waits
// for it (the quest log the loop holds). An accepted interaction goes out
// of the loop (QuestConfig.Interact), where the world records the INTERACT
// fact through the quest port in its own transaction; Interacted then
// answers the receipt. Every refusal answers at once; no refusal moves
// anything.

// Interact is one interaction point of the map (a marker of type
// INTERACT): Enabled is the marker's enabled flag.
type Interact struct {
	ID       string
	Center   geom.Pt
	RadiusMM int64
	Enabled  bool
}

// InteractRequest is an accepted interaction handed out of the loop.
type InteractRequest struct {
	Character port.CharacterID
	RequestID string
	Marker    string
	Map       string
}

// interactCommand judges InteractRequest; it reports whether cmd was one.
func (s *Scene) interactCommand(t zone.Tick, cmd *port.Command, e *entity.Entity) bool {
	in := cmd.Envelope.GetInteractRequest()
	if in == nil {
		return false
	}
	q := InteractRequest{Character: e.Character, RequestID: cmd.Envelope.GetRequestId(), Marker: in.GetMarkerId(),
		Map: s.cfg.MapID}
	if code := s.interactCheck(e, q.Marker); code != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		s.interactReceipt(t, e, q, code)
		return true
	}
	if s.cfg.Quests == nil || s.cfg.Quests.Interact == nil {
		s.interactReceipt(t, e, q, pb.ErrorCode_ERROR_CODE_NOT_IMPLEMENTED)
		return true
	}
	s.cfg.Quests.Interact(q)
	return true
}

// interactCheck is the code refusing e's interaction with point id, or
// UNSPECIFIED when it may go ahead.
func (s *Scene) interactCheck(e *entity.Entity, id string) pb.ErrorCode {
	var pt *Interact
	for i := range s.cfg.Interacts {
		if s.cfg.Interacts[i].ID == id {
			pt = &s.cfg.Interacts[i]
		}
	}
	switch {
	case pt == nil:
		return pb.ErrorCode_ERROR_CODE_WORLD_TARGET_NOT_FOUND
	case !pt.Enabled:
		return pb.ErrorCode_ERROR_CODE_WORLD_INTERACT_DISABLED
	case !e.Alive:
		return pb.ErrorCode_ERROR_CODE_WORLD_ENTITY_DEAD
	case !geom.InCircle(pt.Center, pt.RadiusMM, e.Move.Pos()):
		return pb.ErrorCode_ERROR_CODE_WORLD_INTERACT_OUT_OF_RANGE
	case !e.Skills.QuestsLoaded || !e.Skills.Quests.Watching(port.QuestInteract, id):
		return pb.ErrorCode_ERROR_CODE_WORLD_INTERACT_CONDITION_UNMET
	}
	return pb.ErrorCode_ERROR_CODE_UNSPECIFIED
}

// Interacted answers interaction q after the world recorded it: accepted
// for code UNSPECIFIED, else refused with code. A player no longer on this
// map gets nothing.
func (s *Scene) Interacted(t zone.Tick, q InteractRequest, code pb.ErrorCode) {
	s.begin(t)
	if e, ok := s.ents.ByCharacter(q.Character); ok {
		s.interactReceipt(t, e, q, code)
	}
}

func (s *Scene) interactReceipt(t zone.Tick, e *entity.Entity, q InteractRequest, code pb.ErrorCode) {
	if s.cfg.Downlink == nil || e.Conn == "" {
		return
	}
	r := &pb.InteractReceipt{MarkerId: q.Marker, Accepted: code == pb.ErrorCode_ERROR_CODE_UNSPECIFIED, ErrorCode: code}
	s.sendLogged(e.Character, e.Conn, q.RequestID, "interact receipt not sent",
		&pb.Envelope{RequestId: q.RequestID, ServerTick: t.Seq, Payload: &pb.Envelope_InteractReceipt{InteractReceipt: r}})
}
