package main

import (
	"fmt"
	"hash/fnv"
	"math"
	"strings"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// Side quest tuning (test-tool values, not gameplay numbers).
const (
	sideSkipFor      = 5 * time.Minute  // a side quest the server did not offer is left alone this long
	sideStuckFor     = 8 * time.Minute  // an accepted side quest without progress this long is given up (for sideSkipFor)
	triggerWait      = 5 * time.Second  // inside a trigger landmark this long without the accept: walk out and back in
	triggerTries     = 3                // entries before a trigger landmark is given up
	personalWait     = 6 * time.Second  // inside a personal unit's trigger circle this long without it: walk out and back in
	circleMarginMm   = 1000             // stand this far inside a circle
	reenterMarginMm  = 3000             // walk this far past a circle's edge to leave it
	observeMarginMm  = 1000             // stay this far inside an observation's range
	observeTurnStepD = math.Pi / 6      // out-point search step around a circle
	sideLogGap       = 30 * time.Second // between two logs of the same side quest skip
)

// ch1SideSkip is a side quest left alone until `until` while the
// character's node and done quests stay as in sig.
type ch1SideSkip struct {
	until time.Time
	sig   string
}

// ch1SideProg is an accepted side quest's objective progress and when it
// last changed.
type ch1SideProg struct {
	sig uint64
	at  time.Time
}

// ch1Circle is the walk into a circle and, when nothing happens inside,
// out past its edge and back in (landmark entry is edge-triggered,
// ISS-362; a beaten personal unit returns only after leaving, P2-A20).
type ch1Circle struct {
	key     string
	inSince time.Time
	out     bool
	outPt   geom.Pt
	tries   int
}

// circleStep is where to go next: the circle (inside inner), the out point
// (within arriveMm), or nowhere (within 0: stand and wait). tries counts
// the entries.
func circleStep(st *ch1Circle, pos, center geom.Pt, r int64, wait time.Duration, now time.Time, standable func(geom.Pt) bool) (geom.Pt, int64) {
	inner := max(r-circleMarginMm, r/2)
	if st.out {
		edge := r + reenterMarginMm/2
		if geom.Dist2(pos, center) < edge*edge {
			return st.outPt, arriveMm
		}
		st.out = false
	}
	if geom.Dist2(pos, center) > inner*inner {
		st.inSince = time.Time{}
		return center, inner
	}
	if st.inSince.IsZero() {
		st.inSince = now
		st.tries++
	}
	if now.Sub(st.inSince) < wait {
		return pos, 0
	}
	st.out, st.inSince = true, time.Time{}
	st.outPt = outPoint(pos, center, r+reenterMarginMm, standable)
	return st.outPt, arriveMm
}

// outPoint is a standable point at distance d from center, first in the
// direction of pos, then turning.
func outPoint(pos, center geom.Pt, d int64, standable func(geom.Pt) bool) geom.Pt {
	a := math.Atan2(float64(pos.Y-center.Y), float64(pos.X-center.X))
	var first geom.Pt
	for i := 0; i < 12; i++ {
		t := a + float64((i+1)/2)*observeTurnStepD*float64(1-2*(i%2))
		q := geom.Pt{X: center.X + int64(math.Round(float64(d)*math.Cos(t))), Y: center.Y + int64(math.Round(float64(d)*math.Sin(t)))}
		if i == 0 {
			first = q
		}
		if standable(q) {
			return q
		}
	}
	return first
}

// enterCircle drives circleStep for the bot; it returns the entries so far.
func (b *ch1Bot) enterCircle(key string, center geom.Pt, r int64, wait time.Duration, now time.Time) int {
	if b.circle.key != key {
		b.circle = ch1Circle{key: key}
	}
	standable := func(p geom.Pt) bool { return b.e.nv == nil || b.e.nv.m.Standable(p) }
	goal, within := circleStep(&b.circle, b.s.st.pos, center, r, wait, now, standable)
	if within == 0 {
		b.br.mv.halt(b.s)
	} else {
		b.goNear(goal, within, now)
	}
	return b.circle.tries
}

// trigger walks into a landmark that accepts the step's quest (P2-B20);
// after triggerTries entries without the accept the quest is skipped.
func (b *ch1Bot) trigger(step ch1Step, now time.Time) {
	if b.enterCircle("trigger:"+step.quest, step.pos, step.withinMm, triggerWait, now) > triggerTries {
		b.skipSide(step.quest, "走进地标没有自动接取 "+step.marker, now)
	}
}

// observe holds a hold-to-observe on a monster of the step (P2-A21): get
// within range, send InteractRequest{target_entity_id}, then stand still
// (no attack, no cast) until the channel completes; an interruption
// makes it try again.
func (b *ch1Bot) observe(step ch1Step, now time.Time) {
	if b.c.observing != 0 {
		b.br.mv.halt(b.s)
		return
	}
	id, ok := b.monsterFor(func(id uint64, e *entityView) bool {
		if !contains(step.templates, b.c.tmpl[id]) || (step.personal && !b.c.personal[id]) {
			return false
		}
		return !step.hasPos || geom.Dist2(e.pos, step.pos) <= killLeashMm*killLeashMm
	})
	if !ok {
		switch {
		case step.personal:
			b.enterCircle("observe:"+step.quest, step.pos, step.withinMm, personalWait, now)
		case step.hasPos:
			b.goNear(step.pos, anchorWaitMm, now)
		}
		return
	}
	reach := max(step.rangeMm-observeMarginMm, 500)
	if !b.goNear(b.s.st.entities[id].pos, reach, now) || now.Sub(b.observeAt) < requestGap {
		return
	}
	b.observeAt = now
	b.s.c.send(&pb.Envelope{RequestId: requestID(), Payload: &pb.Envelope_InteractRequest{InteractRequest: &pb.InteractRequest{TargetEntityId: id}}})
	b.log.Info("观察", "quest", step.quest, "target", id, "template", b.c.tmpl[id])
}

// walk goes to the step's position (within its radius when it has one).
func (b *ch1Bot) walk(step ch1Step, now time.Time) {
	if !step.hasPos {
		return
	}
	within := int64(arriveMm)
	if step.withinMm > 0 {
		within = max(min(within, step.withinMm-circleMarginMm), step.withinMm/2)
	}
	b.goNear(step.pos, within, now)
}

func (b *ch1Bot) sideSig() string { return fmt.Sprintf("%d|%d", b.c.node, len(b.done)) }

// skipSide leaves side quest q alone for a while.
func (b *ch1Bot) skipSide(q, why string, now time.Time) {
	if s, ok := b.sideSkip[q]; ok && now.Before(s.until) {
		return
	}
	b.sideSkip[q] = ch1SideSkip{until: now.Add(sideSkipFor), sig: b.sideSig()}
	b.lastErr = fmt.Sprintf("支线 %s 暂不做：%s", q, why)
	b.log.Warn("支线暂不做", "quest", q, "why", why, "node", b.c.node)
}

// skipView is the side quests skipped now (a skip ends at its time or
// when the node or the done quests change).
func (b *ch1Bot) skipView(now time.Time) map[string]bool {
	out := map[string]bool{}
	sig := b.sideSig()
	for id, s := range b.sideSkip {
		if now.Before(s.until) && s.sig == sig {
			out[id] = true
		} else {
			delete(b.sideSkip, id)
		}
	}
	return out
}

func gateOf(s ch1Step) string {
	if !s.gate {
		return ""
	}
	return strings.TrimPrefix(s.phase, "pre:")
}

// trackSide records side quests from the tracker: accepted when one
// appears, done when the tracker drops it (delivered without a hand-in;
// a hand-in is recorded from its result). It also notes the landmarks the
// bot stands in.
func (b *ch1Bot) trackSide(now time.Time) {
	for _, id := range b.c.takeRemoved() {
		if q, ok := b.d.sideQuest(id); ok && !b.done[id] {
			b.done[id] = true
			b.rec.sideCompleted(id, now, q.submitNPC == "")
			b.log.Info("支线完成", "quest", id, "t", mmss(now.Sub(b.rec.start)))
		}
	}
	for _, q := range b.c.questList() {
		if id := q.GetQuestId(); isSide(b.d, q) && !b.done[id] && !b.rec.hasSide(id) {
			b.rec.sideAccepted(id, gateOf(b.step), now)
			b.log.Info("支线接取", "quest", id, "gate", gateOf(b.step), "t", mmss(now.Sub(b.rec.start)))
		}
	}
	for id, lm := range b.d.landmarks {
		if geom.Dist2(b.s.st.pos, lm.center) <= lm.radiusMm*lm.radiusMm {
			b.visited[id] = true
		}
	}
}

// noteSideTime books the gate time of a side step: on the accepted quest,
// or as going to take one.
func (b *ch1Bot) noteSideTime(step ch1Step, dt time.Duration) {
	if !step.side || !step.gate {
		return
	}
	if b.rec.hasSide(step.quest) {
		b.rec.sideGate(step.quest, dt)
		return
	}
	b.rec.sidePrep(gateOf(step), dt)
}

// watchSide gives up an accepted side quest whose objectives have not
// moved for sideStuckFor while the bot worked on it.
func (b *ch1Bot) watchSide(step ch1Step, now time.Time) {
	q := b.c.quests[step.quest]
	if !step.side || q == nil {
		return
	}
	h := fnv.New64a()
	fmt.Fprintf(h, "%d;", q.GetState())
	for _, o := range q.GetObjectives() {
		fmt.Fprintf(h, "%s=%d;", o.GetObjectiveId(), o.GetCurrent())
	}
	sig := h.Sum64()
	p, ok := b.sideProg[step.quest]
	if !ok || p.sig != sig {
		b.sideProg[step.quest] = ch1SideProg{sig: sig, at: now}
		return
	}
	if now.Sub(p.at) > sideStuckFor {
		b.skipSide(step.quest, fmt.Sprintf("%v 没有进展（%s）", sideStuckFor, step), now)
		b.sideProg[step.quest] = ch1SideProg{sig: sig, at: now}
	}
}

// sideMenu is the side quest a talk step went to take (""), and skips it
// when the NPC's menu does not offer it.
func (b *ch1Bot) sideMenu(m *pb.NpcServiceMenu, now time.Time) string {
	if !b.step.side || b.step.kind != stepTalk {
		return ""
	}
	want := b.step.quest
	if _, active := b.c.quests[want]; active || m.GetNpcId() != b.step.npc {
		return want
	}
	for _, e := range m.GetQuests() {
		if e.GetQuestId() == want {
			return want
		}
	}
	b.skipSide(want, "NPC "+m.GetNpcId()+" 菜单没有列出", now)
	return want
}

// sideSubmitted records a side quest hand-in from its result.
func (b *ch1Bot) sideSubmitted(quest string, r ch1Reply, now time.Time) {
	stone := r.byRef[b.d.stoneWallet]
	if b.d.stoneWallet != spiritStone {
		stone += r.byRef[spiritStone]
	}
	b.rec.sideCompleted(quest, now, false)
	b.rec.sideReward(quest, r.cult, stone)
}
