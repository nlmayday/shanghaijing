package main

import (
	"slices"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// planSideWork is side quest work at the gate `gate` (the grind step of
// the next main quest): hand in a completed side quest, else the next
// objective of an accepted one, else a side quest to take. The step keeps
// the gate's phase, flag and node, so the wait is still counted as the
// gate's, and is marked side.
func planSideWork(v ch1View, side []*pb.QuestTrack, gate ch1Step) (ch1Step, bool) {
	s, ok := sideTrackedStep(v, side)
	if !ok {
		s, ok = sideTakeStep(v)
	}
	if !ok {
		return ch1Step{}, false
	}
	s.phase, s.gate, s.needNode, s.side = gate.phase, true, gate.needNode, true
	return s, true
}

func sideTrackedStep(v ch1View, side []*pb.QuestTrack) (ch1Step, bool) {
	for _, q := range side {
		if q.GetState() == pb.QuestState_QUEST_STATE_COMPLETABLE && !v.skip[q.GetQuestId()] {
			if s, ok := planSubmit(v.data, q); ok {
				return s, true
			}
		}
	}
	for _, q := range side {
		if q.GetState() == pb.QuestState_QUEST_STATE_ACTIVE && !v.skip[q.GetQuestId()] {
			if s, ok := planObjective(v, q); ok {
				return s, true
			}
		}
	}
	return ch1Step{}, false
}

// sideTakeStep goes for the first side quest (configuration order) that
// the bot can do and whose prerequisites and node are met: a prerequisite
// landmark first, then the trigger landmark or the accept NPC. Whether the
// server really offers it is judged at the NPC (its menu) or by the
// trigger accepting it; a refusal comes back as v.skip.
func sideTakeStep(v ch1View) (ch1Step, bool) {
	shown := map[string]bool{}
	for _, q := range v.quests {
		shown[q.GetQuestId()] = true
	}
	d := v.data
	for _, q := range d.side {
		if v.done[q.id] || shown[q.id] || v.skip[q.id] || v.node < q.requiredNode || !d.sideSupported(q) {
			continue
		}
		if !allDone(q.prereqs, v.done) {
			continue
		}
		return sideAcceptStep(v, q), true
	}
	return ch1Step{}, false
}

func allDone(ids []string, done map[string]bool) bool {
	for _, id := range ids {
		if !done[id] {
			return false
		}
	}
	return true
}

func sideAcceptStep(v ch1View, q ch1Side) ch1Step {
	d := v.data
	for _, id := range q.landmarks {
		if !v.visited[id] {
			lm := d.landmarks[id]
			return ch1Step{kind: stepWalk, quest: q.id, pos: lm.center, hasPos: true, withinMm: lm.radiusMm, why: "地标前置 " + id}
		}
	}
	if q.trigger != "" {
		lm := d.landmarks[q.trigger]
		return ch1Step{kind: stepTrigger, quest: q.id, marker: q.trigger, pos: lm.center, hasPos: true, withinMm: lm.radiusMm,
			why: "走进地标接取 " + q.trigger}
	}
	pos, has := posOf(d.npcPos, q.acceptNPC)
	return ch1Step{kind: stepTalk, npc: q.acceptNPC, quest: q.id, pos: pos, hasPos: has, why: "接取支线"}
}

// planGroupStep interacts with the group's first marker the server has
// not confirmed (done is InteractGroupProgress.done_marker_ids; after a
// RESET it is empty, so the bot starts over from the first).
func planGroupStep(g ch1Group, done []string, d *ch1Data, s *ch1Step) {
	s.kind = stepInteract
	for _, mk := range g.markers {
		if slices.Contains(done, mk) {
			continue
		}
		s.marker = mk
		if m, ok := d.markers[mk]; ok {
			s.pos, s.hasPos = m.Center, true
		}
		return
	}
	s.kind, s.why = stepWait, "交互组已全部完成，等服务端计数 "+g.id
}

// personalKill turns a kill step on a personal unit's template (a KILL
// row of quest/personal_units) into a fight of that unit only, at its
// trigger circle.
func personalKill(d *ch1Data, s *ch1Step) {
	for _, t := range s.templates {
		if pu, ok := d.personalFor(objKill, t); ok {
			s.templates, s.personal = []string{pu.monster}, true
			s.pos, s.hasPos, s.withinMm = pu.center, true, pu.radiusMm
			return
		}
	}
}

// planObserveStep observes a monster of the observation row; the personal
// unit of the same mechanic gives the place to make it appear, a wild
// template its spawn circle.
func planObserveStep(d *ch1Data, mech string, ob ch1Observe, s *ch1Step) {
	s.kind, s.templates, s.rangeMm = stepObserve, ob.monsters, ob.rangeMm
	if pu, ok := d.personalFor(objMechanic, mech); ok {
		s.personal, s.pos, s.hasPos, s.withinMm = true, pu.center, true, pu.radiusMm
		return
	}
	if s.hasPos {
		return
	}
	for _, t := range ob.monsters {
		if at, ok := d.monsterHome[t]; ok {
			s.pos, s.hasPos = at, true
			return
		}
	}
}
