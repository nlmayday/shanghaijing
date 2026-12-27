package scene

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/igroup"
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
//
// Ordered groups (P2-A19, igroup): a point in a group of this map whose
// mechanic event an objective of the player waits for is a step of that
// group. The steps live here only (entity.Ordered) and hand out nothing;
// a wrong step resets them or is refused (the group's wrong_order), and
// the receipt tells the player the steps done. The last step goes out of
// the loop like a plain interaction but as the group's MECHANIC fact; the
// receipt answers after the commit. A completed group's points hand the
// completion out again (a replay or a retry after a failed record: the
// root is fixed per character, map and group, so it counts once).

// Interact is one interaction point of the map (a marker of type
// INTERACT): Enabled is the marker's enabled flag.
type Interact struct {
	ID       string
	Center   geom.Pt
	RadiusMM int64
	Enabled  bool
}

// InteractRequest is an accepted interaction handed out of the loop.
// Group and Mechanic are set for the last step of an ordered group: the
// world records the group's MECHANIC fact instead of an INTERACT one.
type InteractRequest struct {
	Character port.CharacterID
	RequestID string
	Marker    string
	Map       string
	Group     string
	Mechanic  string
}

// interactCommand judges InteractRequest; it reports whether cmd was one.
func (s *Scene) interactCommand(t zone.Tick, cmd *port.Command, e *entity.Entity) bool {
	in := cmd.Envelope.GetInteractRequest()
	if in == nil {
		return false
	}
	if s.observeCommand(t, cmd, e) { // an entity named: hold-to-observe (P2-A21)
		return true
	}
	q := InteractRequest{Character: e.Character, RequestID: cmd.Envelope.GetRequestId(), Marker: in.GetMarkerId(),
		Map: s.cfg.MapID}
	if code := s.interactCheck(e, q.Marker); code != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		s.interactReceipt(t, e, q, code, nil)
		return true
	}
	if g, ok := s.watchedGroup(e, q.Marker); ok {
		s.groupStep(t, e, q, g)
		return true
	}
	if !e.Skills.Quests.Watching(port.QuestInteract, q.Marker) {
		s.interactReceipt(t, e, q, pb.ErrorCode_ERROR_CODE_WORLD_INTERACT_CONDITION_UNMET, nil)
		return true
	}
	s.handOutInteract(t, e, q, nil)
	return true
}

// handOutInteract gives q to the world, or answers NOT_IMPLEMENTED
// without a quest book.
func (s *Scene) handOutInteract(t zone.Tick, e *entity.Entity, q InteractRequest, gp *pb.InteractGroupProgress) {
	if s.cfg.Quests == nil || s.cfg.Quests.Interact == nil {
		s.interactReceipt(t, e, q, pb.ErrorCode_ERROR_CODE_NOT_IMPLEMENTED, gp)
		return
	}
	s.cfg.Quests.Interact(q)
}

// interactCheck is the code refusing e's interaction with point id before
// any objective is looked at, or UNSPECIFIED when it may go ahead.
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
	case !e.Skills.QuestsLoaded:
		return pb.ErrorCode_ERROR_CODE_WORLD_INTERACT_CONDITION_UNMET
	}
	return pb.ErrorCode_ERROR_CODE_UNSPECIFIED
}

// watchedGroup is the ordered group of point id on this map when an
// objective of e waits for its mechanic event.
func (s *Scene) watchedGroup(e *entity.Entity, id string) (igroup.Group, bool) {
	g, ok := s.cfg.InteractGroups.Of(s.cfg.MapID, id)
	if !ok || !e.Skills.Quests.Watching(port.QuestMechanic, g.Mechanic) {
		return igroup.Group{}, false
	}
	return g, true
}

// groupStep applies e's interaction q as a step of group g.
func (s *Scene) groupStep(t zone.Tick, e *entity.Entity, q InteractRequest, g igroup.Group) {
	p, out := g.Step(e.Ordered[g.ID], q.Marker)
	q.Group = g.ID
	if out == igroup.Refused {
		s.interactReceipt(t, e, q, pb.ErrorCode_ERROR_CODE_WORLD_INTERACT_WRONG_ORDER, groupProgress(g, p, false))
		return
	}
	if e.Ordered == nil {
		e.Ordered = map[string]igroup.Progress{}
	}
	e.Ordered[g.ID] = p
	if out == igroup.Completed || out == igroup.AlreadyComplete {
		q.Mechanic = g.Mechanic
		s.handOutInteract(t, e, q, groupProgress(g, p, false))
		return
	}
	gp := groupProgress(g, p, false)
	gp.OrderReset = out == igroup.Reset
	s.interactReceipt(t, e, q, pb.ErrorCode_ERROR_CODE_UNSPECIFIED, gp)
}

// groupProgress is p on g as the receipt carries it; completed only once
// the completion committed.
func groupProgress(g igroup.Group, p igroup.Progress, committed bool) *pb.InteractGroupProgress {
	return &pb.InteractGroupProgress{GroupId: g.ID, DoneMarkerIds: g.Done(p), Completed: p.Complete && committed}
}

// Interacted answers interaction q after the world recorded it: accepted
// for code UNSPECIFIED, else refused with code. A player no longer on this
// map gets nothing.
func (s *Scene) Interacted(t zone.Tick, q InteractRequest, code pb.ErrorCode) {
	s.begin(t)
	e, ok := s.ents.ByCharacter(q.Character)
	if !ok {
		return
	}
	var gp *pb.InteractGroupProgress
	if g, found := s.cfg.InteractGroups.Of(q.Map, q.Marker); found && q.Group == g.ID {
		gp = groupProgress(g, e.Ordered[g.ID], code == pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	}
	s.interactReceipt(t, e, q, code, gp)
}

func (s *Scene) interactReceipt(t zone.Tick, e *entity.Entity, q InteractRequest, code pb.ErrorCode,
	gp *pb.InteractGroupProgress) {
	if s.cfg.Downlink == nil || e.Conn == "" {
		return
	}
	r := &pb.InteractReceipt{MarkerId: q.Marker, Accepted: code == pb.ErrorCode_ERROR_CODE_UNSPECIFIED, ErrorCode: code,
		Group: gp}
	s.sendLogged(e.Character, e.Conn, q.RequestID, "interact receipt not sent",
		&pb.Envelope{RequestId: q.RequestID, ServerTick: t.Seq, Payload: &pb.Envelope_InteractReceipt{InteractReceipt: r}})
}
