package scene

import (
	"slices"

	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// The new-player tutorial on the map loop (P2-B15; 14 §7.2). Progress
// commits outside the loop (domain/tutorial): the loop holds the active
// step read from the database (applied by version through TutorialLoaded;
// SelfState.tutorial and one TutorialStepUpdate per change), reports the
// facts that step waits for (TutorialConfig.Record) and hands the skip,
// replay and help requests out (TutorialConfig.Command; the answer comes
// back through TutorialAnswered). The loop judges nothing itself beyond
// filtering the facts to the active step; the domain decides.

// TutorialConfig wires the tutorial of a scene. Every callback runs on the
// loop and must not block.
type TutorialConfig struct {
	// Marker resolves a map marker of this map to its centre (the world
	// marker positions sent to the client and the ENTER_RADIUS circles).
	Marker func(id string) (geom.Pt, bool)
	// Record receives a fact the active step of a character waits for.
	Record func(port.CharacterID, port.TutorialFact)
	// Reload receives the character whose tutorial needs reading (after a
	// committed TUTORIAL_SKIP).
	Reload func(port.CharacterID)
	// Command receives the skip item, replay and help requests; nil
	// answers them NOT_IMPLEMENTED.
	Command func(TutorialRequest)
}

// TutorialRequest is a TutorialSkipItem, TutorialReplay (Kind set) or
// TutorialHelpRequest (Kind UNSPECIFIED) handed out of the loop.
type TutorialRequest struct {
	Character port.CharacterID
	RequestID string
	Kind      pb.TutorialCommandKind
	FlowID    string
}

// tutorialCommand handles the three tutorial requests; it reports whether
// cmd was one.
func (s *Scene) tutorialCommand(t zone.Tick, cmd *port.Command, e *entity.Entity) bool {
	q := TutorialRequest{Character: e.Character, RequestID: cmd.Envelope.GetRequestId()}
	switch p := cmd.Envelope.GetPayload().(type) {
	case *pb.Envelope_TutorialSkipItem:
		q.Kind, q.FlowID = pb.TutorialCommandKind_TUTORIAL_COMMAND_KIND_SKIP_ITEM, p.TutorialSkipItem.GetFlowId()
	case *pb.Envelope_TutorialReplay:
		q.Kind, q.FlowID = pb.TutorialCommandKind_TUTORIAL_COMMAND_KIND_REPLAY, p.TutorialReplay.GetFlowId()
	case *pb.Envelope_TutorialHelpRequest:
	default:
		return false
	}
	if s.cfg.Tutorials == nil || s.cfg.Tutorials.Command == nil {
		s.reply(t, cmd, e, pb.ErrorCode_ERROR_CODE_NOT_IMPLEMENTED)
		return true
	}
	s.cfg.Tutorials.Command(q)
	return true
}

// TutorialAnswered sends the answer to request q: an ErrorReply for a
// non-zero code, else the receipt or the help list. A player no longer on
// this map gets nothing.
func (s *Scene) TutorialAnswered(t zone.Tick, q TutorialRequest, receipt *pb.TutorialCommandReceipt,
	help *pb.TutorialHelpList, code pb.ErrorCode) {
	s.begin(t)
	e, ok := s.ents.ByCharacter(q.Character)
	if !ok || s.cfg.Downlink == nil || e.Conn == "" {
		return
	}
	if code != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		s.replyID(t, e, q.RequestID, code)
		return
	}
	env := &pb.Envelope{RequestId: q.RequestID, ServerTick: t.Seq}
	if help != nil {
		env.Payload = &pb.Envelope_TutorialHelpList{TutorialHelpList: help}
	} else {
		env.Payload = &pb.Envelope_TutorialCommandReceipt{TutorialCommandReceipt: receipt}
	}
	s.sendLogged(e.Character, e.Conn, q.RequestID, "tutorial answer not sent", env)
}

// TutorialLoaded applies a character's tutorial when it is newer than the
// one the loop holds; a changed step goes to the player as a
// TutorialStepUpdate, and a delivery the read made refreshes its asset
// views.
func (s *Scene) TutorialLoaded(t zone.Tick, c port.CharacterID, st port.TutorialState) {
	s.begin(t)
	e, ok := s.ents.ByCharacter(c)
	if !ok || s.cfg.Tutorials == nil {
		return
	}
	if st.Grant != nil && s.cfg.Assets != nil {
		s.cfg.Assets.Refresh(c, tutorialViews)
	}
	if st.Drop != nil && st.Drop.MapInstance == s.mapInstance() && s.gnd != nil {
		s.restoreDrop(t, *st.Drop) // the tutorial weapon at the player's feet (ISS-331)
	}
	st.Drop = nil
	held := e.Skills.Tutorial
	if e.Skills.TutorialLoaded && st.Version <= held.Version {
		return
	}
	if st.Update == nil && held.Update.GetStep() != nil {
		// A reload that ended the flow (一键跳过教学) carries no update:
		// push the end the command call would have pushed.
		st.Update = &pb.TutorialStepUpdate{FlowId: held.Update.GetFlowId()}
	}
	st.Update = s.placeMarkers(st.Update)
	st.Grant = nil
	e.Skills.Tutorial, e.Skills.TutorialLoaded = st, true
	if held.Watch.Step != st.Watch.Step {
		e.Skills.TutorialHits, e.Skills.TutorialAt = nil, false
	}
	if st.Update != nil && !proto.Equal(held.Update, st.Update) {
		s.Emit(t, wsync.Event{Subject: e.ID, Private: true,
			Msg: &pb.WorldEvent{Event: &pb.WorldEvent_TutorialStepUpdate{TutorialStepUpdate: st.Update}}})
	}
	if st.Update.GetStep() == nil {
		e.Skills.Tutorial.Update = nil // ended: SelfState.tutorial carries only an active step
	}
}

// tutorialViews are the views a tutorial delivery changes (bag or reward
// stash).
var tutorialViews = []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_CONTAINERS,
	pb.AssetViewKind_ASSET_VIEW_KIND_PENDING_CLAIMS}

// joinTutorial gives the arriving player's tutorial markers on this map
// their positions (the join snapshot's SelfState.tutorial).
func (s *Scene) joinTutorial(e *entity.Entity) {
	if s.cfg.Tutorials != nil && e.Skills.TutorialLoaded {
		e.Skills.Tutorial.Update = s.placeMarkers(e.Skills.Tutorial.Update)
	}
}

// placeMarkers is up with the world markers of this map given their
// positions (a copy; markers of another map are left without one).
func (s *Scene) placeMarkers(up *pb.TutorialStepUpdate) *pb.TutorialStepUpdate {
	if up.GetStep() == nil || s.cfg.Tutorials.Marker == nil {
		return up
	}
	out, _ := proto.Clone(up).(*pb.TutorialStepUpdate)
	for _, h := range out.GetStep().GetHighlights() {
		w := h.GetWorld()
		if w == nil || w.GetPosition() != nil {
			continue
		}
		if p, ok := s.cfg.Tutorials.Marker(w.GetMarkerId()); ok {
			w.Position = &pb.Vec2{XMm: int32(p.X), YMm: int32(p.Y)}
		}
	}
	return out
}

// tutorialRecord reports fact f of e when its active step waits for one
// of f's kind, with where e stands (ISS-331: the weapon drops there).
func (s *Scene) tutorialRecord(e *entity.Entity, f port.TutorialFact) {
	if s.cfg.Tutorials == nil || s.cfg.Tutorials.Record == nil || !e.Skills.TutorialLoaded {
		return
	}
	p := e.Move.Pos()
	f.At = port.TutorialSpot{MapID: s.cfg.MapID, MapInstance: s.mapInstance(), XMM: int32(p.X), YMM: int32(p.Y)}
	s.cfg.Tutorials.Record(e.Character, f)
}

// tutorialWaits reports whether e's active step waits for completion
// kind (a SKILL_HIT_AND_KILL step waits for kills too).
func tutorialWaits(e *entity.Entity, kinds ...string) bool {
	return e.Skills.TutorialLoaded && slices.Contains(kinds, e.Skills.Tutorial.Watch.Completion)
}

// tutorialAreas reports the players who walked into their ENTER_RADIUS
// step's circle this tick (once per step).
func (s *Scene) tutorialAreas() {
	if s.cfg.Tutorials == nil || s.cfg.Tutorials.Marker == nil {
		return
	}
	for _, e := range s.ents.All() {
		if e.Kind != entity.Player || !e.Alive || e.Skills.TutorialAt || !tutorialWaits(e, port.TutorialEnterRadius) {
			continue
		}
		w := e.Skills.Tutorial.Watch
		if w.MapID != "" && w.MapID != s.cfg.MapID {
			continue
		}
		for _, m := range w.Markers {
			if c, ok := s.cfg.Tutorials.Marker(m); ok && geom.InCircle(c, w.RadiusMM, e.Move.Pos()) {
				e.Skills.TutorialAt = true
				s.tutorialRecord(e, port.TutorialFact{Kind: port.TutorialEnterRadius, Ref: m})
				break
			}
		}
	}
}

// tutorialOnHit remembers the monsters a player hit with a skill other
// than its basic attack while its step waits for a skill kill.
func (s *Scene) tutorialOnHit(atk, tgt *entity.Entity, skill build.SkillID) {
	if atk == nil || tgt == nil || atk.Kind != entity.Player || tgt.Kind != entity.Monster ||
		skill == "" || skill == atk.Skills.Basic || !tutorialWaits(atk, port.TutorialSkillKill) {
		return
	}
	if !slices.Contains(atk.Skills.TutorialHits, uint64(tgt.ID)) {
		atk.Skills.TutorialHits = append(atk.Skills.TutorialHits, uint64(tgt.ID))
	}
}

// tutorialAfterKill reports a committed kill to the eligible characters
// here whose step waits for that monster.
func (s *Scene) tutorialAfterKill(p lootplan.Plan) {
	if s.cfg.Tutorials == nil {
		return
	}
	for _, c := range p.Attribution.Eligible {
		e, ok := s.ents.ByCharacter(port.CharacterID(c))
		// ISS-411②: a GM-spawned monster moves only test accounts' tutorials.
		if !ok || (p.Source.GMSpawned && !e.Profile.TestAccount) || !tutorialWaits(e, port.TutorialKill, port.TutorialSkillKill) ||
			!slices.Contains(e.Skills.Tutorial.Watch.Targets, p.Source.MonsterTemplateID) {
			continue
		}
		hit := slices.Contains(e.Skills.TutorialHits, p.Source.MonsterEntityID)
		s.tutorialRecord(e, port.TutorialFact{Kind: port.TutorialKill, Ref: p.Source.MonsterTemplateID, SkillHit: hit})
	}
}

// tutorialCommitted reports a committed equip or lock and asks for the
// tutorial after a committed skip.
func (s *Scene) tutorialCommitted(c port.CharacterID, ac *pb.AssetCommand) {
	e, ok := s.ents.ByCharacter(c)
	if !ok || s.cfg.Tutorials == nil {
		return
	}
	switch ac.GetOperation() {
	case pb.AssetOperation_ASSET_OPERATION_ITEM_EQUIP:
		if tutorialWaits(e, port.TutorialEquip) {
			s.tutorialRecord(e, port.TutorialFact{Kind: port.TutorialEquip})
		}
	case pb.AssetOperation_ASSET_OPERATION_ITEM_LOCK:
		s.tutorialAction(e, port.TutorialActionLock)
	case pb.AssetOperation_ASSET_OPERATION_TUTORIAL_SKIP:
		if s.cfg.Tutorials.Reload != nil {
			s.cfg.Tutorials.Reload(c)
		}
	}
}

// tutorialAction reports panel action id when e's step waits for it.
func (s *Scene) tutorialAction(e *entity.Entity, id string) {
	if tutorialWaits(e, port.TutorialPanel) && e.Skills.Tutorial.Watch.Action == id {
		s.tutorialRecord(e, port.TutorialFact{Kind: port.TutorialPanel, Ref: id})
	}
}

// tutorialTalk reports an opened menu of NPC npcID when e's step waits
// for talking to it.
func (s *Scene) tutorialTalk(e *entity.Entity, npcID string) {
	if tutorialWaits(e, port.TutorialDialogue) && e.Skills.Tutorial.Watch.NPC == npcID {
		s.tutorialRecord(e, port.TutorialFact{Kind: port.TutorialDialogue, Ref: npcID})
	}
}

// tutorialWindup reports the trigger HEAVY_WINDUP_TARGETED (ISS-223,
// 总指挥 2026-12-28) when monster m just started the windup of a heavy
// skill with a warning (cast.Entry.WarnedHeavy, from skills.yaml) aimed at
// a player whose tutorial still waits for that trigger. Only the cast's
// target is told; the domain starts the flow once and the state it hands
// back no longer lists the trigger.
func (s *Scene) tutorialWindup(m *entity.Entity, id build.SkillID, target entity.ID) {
	if s.cfg.Tutorials == nil || m.Kind != entity.Monster || !m.Cast.Active {
		return
	}
	en, ok := s.cfg.Skills.Book().Entry(id)
	if !ok || !en.WarnedHeavy() {
		return
	}
	p, ok := s.ents.Get(target)
	if !ok || p.Kind != entity.Player || !p.Alive || !p.Skills.TutorialLoaded ||
		!slices.Contains(p.Skills.Tutorial.Watch.Triggers, port.TutorialHeavyWindup) {
		return
	}
	s.tutorialRecord(p, port.TutorialFact{Kind: port.TutorialHeavyWindup})
}
