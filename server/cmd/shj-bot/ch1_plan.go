package main

import (
	"fmt"
	"sort"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// stepKind is what the chapter bot does next.
type stepKind int

const (
	stepWait stepKind = iota
	stepWalk
	stepKill
	stepEquip
	stepTalk
	stepInteract
	stepGrind
	stepFinished
	stepObserve // hold-to-observe a monster (P2-A21)
	stepTrigger // walk into a landmark that accepts a quest (P2-B20)
)

func (k stepKind) String() string {
	return [...]string{"wait", "walk", "kill", "equip", "talk", "interact", "grind", "finished", "observe", "trigger"}[k]
}

// phaseTutorial labels the forced tutorial in the recorder.
const phaseTutorial = "tutorial"

// ch1Step is one decision of the planner.
type ch1Step struct {
	kind   stepKind
	pos    geom.Pt
	hasPos bool
	// templates are the monsters to fight (empty: any non-elite).
	templates []string
	basicOnly bool // the tutorial step allows only the basic attack
	useSkill  bool // lead with a class skill (tutorial skill step)
	mechanic  bool // fight to trigger a mechanic (heavy-hit dodge), not to kill
	npc       string
	quest     string
	marker    string
	needNode  uint32
	gate      bool
	phase     string
	why       string
	// side: the step is side quest work at a gate (quest is the side
	// quest; phase, gate and needNode are the gate's). personal: fight or
	// observe only the bot's personal quest unit (P2-A20).
	side, personal bool
	// withinMm is how close a walk goes (a landmark's discover radius, a
	// personal unit's trigger circle; 0: the default); rangeMm is an
	// observation's range (P2-A21).
	withinMm, rangeMm int64
}

func (s ch1Step) String() string {
	out := s.kind.String()
	if s.quest != "" {
		out += " " + s.quest
	}
	if s.npc != "" {
		out += " npc=" + s.npc
	}
	if s.marker != "" {
		out += " marker=" + s.marker
	}
	if len(s.templates) > 0 {
		out += fmt.Sprintf(" monsters=%v", s.templates)
	}
	if s.needNode > 0 {
		out += fmt.Sprintf(" node>=%d", s.needNode)
	}
	if s.hasPos {
		out += fmt.Sprintf(" at=(%.1f,%.1f)m", float64(s.pos.X)/1000, float64(s.pos.Y)/1000)
	}
	return out
}

// ch1View is what the planner decides on: the server's tutorial step and
// quest tracker, the character's node, and the quests the bot saw done.
type ch1View struct {
	data     *ch1Data
	tutorial *pb.TutorialStep
	quests   []*pb.QuestTrack
	node     uint32
	done     map[string]bool
	// skip are side quests the server did not offer or the bot gave up
	// (for a while); visited the landmarks the bot has stood in; groups
	// each ordered group's done markers from the server's receipts.
	skip, visited map[string]bool
	groups        map[string][]string
}

// planCh1 is the next step: the forced tutorial first, then a quest to hand
// in, then the first unfinished objective of an active main quest, then
// the next quest of the chain. When its node is not reached (a gate), side
// quest work comes before grinding: an accepted side quest's objectives,
// else a side quest to take (ch1_side_plan.go).
func planCh1(v ch1View) ch1Step {
	if st := v.tutorial; st != nil && st.GetMode() == pb.TutorialMode_TUTORIAL_MODE_FORCED {
		if s, ok := planTutorial(v.data, st); ok {
			return s
		}
	}
	main, side := splitQuests(v.data, v.quests)
	for _, q := range main {
		if q.GetState() == pb.QuestState_QUEST_STATE_COMPLETABLE {
			if s, ok := planSubmit(v.data, q); ok {
				return s
			}
		}
	}
	for _, q := range main {
		if q.GetState() == pb.QuestState_QUEST_STATE_ACTIVE {
			if s, ok := planObjective(v, q); ok {
				return s
			}
		}
	}
	next := planNext(v)
	if next.kind != stepGrind {
		return next
	}
	if s, ok := planSideWork(v, side, next); ok {
		return s
	}
	return next
}

// splitQuests is the tracker in track order, side quests (configured or of
// kind SIDE) apart from the rest.
func splitQuests(d *ch1Data, quests []*pb.QuestTrack) (main, side []*pb.QuestTrack) {
	all := append([]*pb.QuestTrack(nil), quests...)
	sort.SliceStable(all, func(i, j int) bool { return all[i].GetTrackOrder() < all[j].GetTrackOrder() })
	for _, q := range all {
		if isSide(d, q) {
			side = append(side, q)
		} else {
			main = append(main, q)
		}
	}
	return main, side
}

func isSide(d *ch1Data, q *pb.QuestTrack) bool {
	_, ok := d.sideQuest(q.GetQuestId())
	return ok || q.GetKind() == pb.QuestKind_QUEST_KIND_SIDE
}

func planTutorial(d *ch1Data, st *pb.TutorialStep) (ch1Step, bool) {
	cfg, ok := d.tutorial[st.GetStepId()]
	if !ok {
		return ch1Step{}, false
	}
	s := ch1Step{phase: phaseTutorial, why: "教学 " + st.GetStepId()}
	if p, ok := worldMarker(st); ok {
		s.pos, s.hasPos = p, true
	} else if len(cfg.markers) > 0 {
		if mk, ok := d.markers[cfg.markers[0]]; ok {
			s.pos, s.hasPos = mk.Center, true
		}
	}
	switch cfg.completion {
	case tutEnterRadius:
		s.kind = stepWalk
	case tutLegalKill:
		s.kind, s.templates, s.basicOnly = stepKill, cfg.targets, true
	case tutSkillKill:
		s.kind, s.templates, s.useSkill = stepKill, cfg.targets, true
	case tutEquip:
		s = ch1Step{kind: stepEquip, phase: phaseTutorial, why: s.why}
	case tutDialogue:
		s = ch1Step{kind: stepTalk, npc: cfg.npc, phase: phaseTutorial, why: s.why}
		s.pos, s.hasPos = posOf(d.npcPos, cfg.npc)
	default:
		return ch1Step{}, false
	}
	return s, true
}

func worldMarker(st *pb.TutorialStep) (geom.Pt, bool) {
	for _, h := range st.GetHighlights() {
		if w := h.GetWorld(); w != nil && w.GetPosition() != nil {
			return toPt(w.GetPosition()), true
		}
	}
	return geom.Pt{}, false
}

func posOf(m map[string]geom.Pt, id string) (geom.Pt, bool) {
	p, ok := m[id]
	return p, ok
}

// planSubmit walks to the hand-in NPC; false for a quest without one (the
// server delivers it on completion, P2-B20).
func planSubmit(d *ch1Data, q *pb.QuestTrack) (ch1Step, bool) {
	s := ch1Step{kind: stepTalk, quest: q.GetQuestId(), npc: q.GetSubmitNpcId(), phase: q.GetQuestId(), why: "交付"}
	if q.GetSubmitMapId() != "" && q.GetSubmitPosition() != nil {
		s.pos, s.hasPos = toPt(q.GetSubmitPosition()), true
		return s, true
	}
	if s.npc == "" {
		if cfg, ok := d.quest(q.GetQuestId()); ok {
			s.npc = cfg.submitNPC
		} else if cfg, ok := d.sideQuest(q.GetQuestId()); ok {
			s.npc = cfg.submitNPC
		}
	}
	if s.npc == "" {
		return ch1Step{}, false
	}
	s.pos, s.hasPos = posOf(d.npcPos, s.npc)
	return s, true
}

// planObjective is the step for the first unfinished objective of q that
// is not locked (P2-B21: locked ones wait for their prerequisites; if all
// that remain are locked, the first of them).
func planObjective(v ch1View, q *pb.QuestTrack) (ch1Step, bool) {
	var pick *pb.QuestObjective
	for _, o := range q.GetObjectives() {
		if o.GetDone() {
			continue
		}
		if pick == nil || (pick.GetLocked() && !o.GetLocked()) {
			pick = o
		}
		if !o.GetLocked() {
			break
		}
	}
	if pick == nil {
		return ch1Step{}, false
	}
	return objectiveStep(v, q, pick), true
}

func objectiveStep(v ch1View, q *pb.QuestTrack, o *pb.QuestObjective) ch1Step {
	d := v.data
	s := ch1Step{quest: q.GetQuestId(), phase: q.GetQuestId(), why: "目标 " + o.GetObjectiveId()}
	if o.GetTargetMapId() != "" && o.GetTargetPosition() != nil {
		s.pos, s.hasPos = toPt(o.GetTargetPosition()), true
	}
	switch objectiveKind(d, o) {
	case objInteract:
		s.kind, s.marker = stepInteract, o.GetInteractMarkerId()
		if !s.hasPos {
			if mk, ok := d.markers[s.marker]; ok {
				s.pos, s.hasPos = mk.Center, true
			}
		}
	case objChoice:
		s.kind, s.npc = stepTalk, speaker(d, q, o)
		s.pos, s.hasPos = posOf(d.npcPos, s.npc)
	case objKill:
		s.kind, s.templates = stepKill, d.objectives[o.GetObjectiveId()].monsters
		personalKill(d, &s)
	case objVisit:
		s.kind = stepWalk
	case objMechanic:
		planMechanic(v, q, o, &s)
	default:
		s.kind, s.why = stepWait, "未知目标类型 "+o.GetObjectiveId()
	}
	return s
}

// planMechanic: an ordered group's next marker, an observation, else the
// fight mechanic of the quest's kill monsters (heavy-hit dodge).
func planMechanic(v ch1View, q *pb.QuestTrack, o *pb.QuestObjective, s *ch1Step) {
	d := v.data
	mech := d.objectives[o.GetObjectiveId()].mechanic
	if g, ok := d.groups[mech]; ok {
		planGroupStep(g, v.groups[g.id], d, s)
		return
	}
	if ob, ok := d.observe[mech]; ok {
		planObserveStep(d, mech, ob, s)
		return
	}
	s.kind, s.mechanic = stepKill, true
	if k, ok := killObjective(d, q); ok {
		s.templates = d.objectives[k.GetObjectiveId()].monsters
		if !s.hasPos && k.GetTargetPosition() != nil {
			s.pos, s.hasPos = toPt(k.GetTargetPosition()), true
		}
		personalKill(d, s)
	}
}

// objectiveKind is the configured kind, or the one the server's fields
// imply when the objective is not in the bot's configuration.
func objectiveKind(d *ch1Data, o *pb.QuestObjective) string {
	if c, ok := d.objectives[o.GetObjectiveId()]; ok && c.kind != "" {
		return c.kind
	}
	switch {
	case o.GetInteractMarkerId() != "":
		return objInteract
	case o.GetDialogue() != nil:
		return objChoice
	}
	return ""
}

// speaker is the NPC whose menu carries the objective's dialogue: the
// first screen's speaker; for a faction-view screen (P2-B19) the speaker
// sent is the faction walker, so the host is the dialogue row's own
// speaker from the configuration.
func speaker(d *ch1Data, q *pb.QuestTrack, o *pb.QuestObjective) string {
	for _, l := range o.GetDialogue().GetLines() {
		if l.GetFactionClassId() != "" {
			if host := d.speakers[l.GetDialogueId()]; host != "" {
				return host
			}
			continue
		}
		if l.GetSpeakerNpcId() != "" {
			return l.GetSpeakerNpcId()
		}
	}
	if host := d.speakers[d.objectives[o.GetObjectiveId()].dialogue]; host != "" {
		return host
	}
	if cfg, ok := d.quest(q.GetQuestId()); ok {
		return cfg.acceptNPC
	}
	if cfg, ok := d.sideQuest(q.GetQuestId()); ok {
		return cfg.acceptNPC
	}
	return ""
}

func killObjective(d *ch1Data, q *pb.QuestTrack) (*pb.QuestObjective, bool) {
	for _, o := range q.GetObjectives() {
		if d.objectives[o.GetObjectiveId()].kind == objKill {
			return o, true
		}
	}
	return nil, false
}

func planNext(v ch1View) ch1Step {
	shown := map[string]bool{}
	for _, q := range v.quests {
		if !isSide(v.data, q) { // side quests never hold the chain
			shown[q.GetQuestId()] = true
		}
	}
	for _, q := range v.data.chain {
		if v.done[q.id] || shown[q.id] {
			continue
		}
		pos, has := posOf(v.data.npcPos, q.acceptNPC)
		if v.node < q.requiredNode {
			return ch1Step{kind: stepGrind, quest: q.id, needNode: q.requiredNode, pos: pos, hasPos: has, phase: "pre:" + q.id, gate: true,
				why: fmt.Sprintf("境界节点 %d < %d", v.node, q.requiredNode)}
		}
		return ch1Step{kind: stepTalk, npc: q.acceptNPC, quest: q.id, pos: pos, hasPos: has, phase: "pre:" + q.id, why: "接取"}
	}
	if len(shown) > 0 {
		return ch1Step{kind: stepWait, why: "任务进行中但没有可做的目标"}
	}
	return ch1Step{kind: stepFinished}
}
