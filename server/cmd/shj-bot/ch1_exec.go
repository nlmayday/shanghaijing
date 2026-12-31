package main

import (
	"fmt"
	"log/slog"
	"math"
	"sort"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// Chapter bot tuning (test-tool values, not gameplay numbers).
const (
	arriveMm            = 1500             // close enough to a walk goal
	interactMarginM     = 800              // stay this far inside an interaction radius
	killLeashMm         = 40000            // monsters this far from a kill anchor are not the objective's
	anchorWaitMm        = 3000             // wait this close to a kill anchor when nothing is in sight
	grindAggroMm        = 30000            // grinding takes monsters this close
	grindRoamCount      = 4                // grinding roams the spawn circles nearest the gate's NPC
	requestGap          = 2 * time.Second  // between two menu opens or interactions
	assetWait           = 6 * time.Second  // an unanswered asset command is given up after this
	viewGap             = 5 * time.Second  // between two bag view requests
	skillBackoff        = 2 * time.Second  // after a refused skill
	loadoutGap          = time.Minute      // between two loadout fixes
	unreachableNote     = 30 * time.Second // between two unreachable-goal log lines
	combatHitMemory     = 8 * time.Second  // an attacker this recent keeps the bot in combat
	defaultRestBelowPct = 60               // between fights, rest (out-of-combat regeneration) below this HP share (-rest-below-pct)
	defaultResumeAtPct  = 90               // and until this share (-resume-at-pct)
	progressEvery       = 2 * time.Minute  // between two progress log lines
	pickupMarginMm      = 800              // stay this far inside the pickup range
)

// ch1Stall is a point where the run made no progress.
type ch1Stall struct {
	At      time.Duration `json:"at_ns"`
	Step    string        `json:"step"`
	Why     string        `json:"why"`
	LastErr string        `json:"last_error"`
	PosMm   [2]int64      `json:"pos_mm"`
	Map     string        `json:"map"`
}

// ch1Bot plays one character through the chapter.
type ch1Bot struct {
	e   *env
	d   *ch1Data
	s   *session
	c   *ch1State
	rec *ch1Recorder
	log *slog.Logger
	br  *brain // basic-attack pacing and the mover

	done       map[string]bool
	step       ch1Step
	stepKey    string
	lastThink  time.Time
	progSig    uint64
	progAt     time.Time
	lastErr    string
	lastErrAt  time.Time
	stalled    *ch1Stall
	unreachLog time.Time

	menuAt, interactAt, viewAt, equipAt, loadoutAt time.Time
	pendingAsset                                   map[string]menuCmd
	pendingAt                                      time.Time
	skillReq                                       map[string]string
	skillWait                                      map[string]time.Time
	target                                         uint64
	respawnAsked                                   time.Time
	roam                                           int
	dodgeUntil                                     int64
	resting                                        bool
	restBelow, restUntil                           int64 // HP shares in percent
	reportAt                                       time.Time
	pickupAt                                       time.Time
	interruptions                                  []time.Duration
	// restCalm: the current rest had a quiet step (a hit after it is an
	// interruption); dead: the bot was dead at the last step.
	restCalm, dead bool
	// drinkRetry and shopRetryAt pace potion use and buying; shopping is
	// set while topping potions up.
	drinkRetry, shopRetryAt time.Time
	shopping                bool
	// shopSkip and shopSkipAt: the last logged reason restock did not go
	// shopping and when (the log is paced by shopNoteGap per reason).
	shopSkip   string
	shopSkipAt time.Time
	g          ch1Guard
	// equipWait: an equip was refused WORLD_IN_COMBAT; no new ITEM_EQUIP
	// until combatExits passes equipWaitMark (the server said "out").
	equipWait     bool
	equipWaitMark int
	equipWaitAt   time.Time
	// healing policy: potion threshold in percent, drink before resting,
	// restock target count.
	potionBelow, potionStock int64
	potionFirst              bool
	// side quest work (ch1_side_exec.go): quests skipped for a while, the
	// landmarks stood in, the circle re-entry walk, the last observe
	// request and per-quest progress for giving up.
	sideSkip  map[string]ch1SideSkip
	visited   map[string]bool
	circle    ch1Circle
	observeAt time.Time
	sideProg  map[string]ch1SideProg
}

func newCh1Bot(e *env, d *ch1Data, s *session, c *ch1State, rec *ch1Recorder, log *slog.Logger, now time.Time) *ch1Bot {
	br := &brain{behavior: "hunt", nv: e.nv} // the chapter plans its own goals; only pacing and the mover are used
	s.safeZone = e.safeZoneFn()
	return &ch1Bot{e: e, d: d, s: s, c: c, rec: rec, log: log, br: br, done: map[string]bool{}, progAt: now, lastThink: now,
		restBelow: defaultRestBelowPct, restUntil: defaultResumeAtPct,
		potionBelow: potionBelowPct, potionStock: potionStock, pendingAsset: map[string]menuCmd{}, skillReq: map[string]string{}, skillWait: map[string]time.Time{},
		sideSkip: map[string]ch1SideSkip{}, visited: map[string]bool{}, sideProg: map[string]ch1SideProg{}}
}

// takeFacts hands the server's news since the last step to the recorder
// and the bot: side quest tracker changes first (a delivered quest's
// pushed rewards are its own), then events, replies and menus.
func (b *ch1Bot) takeFacts(now time.Time) {
	b.trackSide(now)
	for _, ev := range b.c.takeEvents() {
		if ev.stone != 0 && ev.currency != b.d.stoneWallet {
			continue
		}
		b.rec.record(ev)
		if ev.death {
			b.noteDeath(ev.at)
		}
	}
	for _, w := range b.c.viewWarns {
		b.log.Warn("资产视图", "why", w)
	}
	b.c.viewWarns = nil
	b.handleReplies(now)
	b.handleMenus(now)
	b.d.markPrereqsDone(b.c.questList(), b.done)
}

// book records the step's phase, gate waiting and side quest time.
func (b *ch1Bot) book(step ch1Step, dt time.Duration, now time.Time) {
	if step.phase != "" {
		b.rec.enter(step.phase, now)
	}
	if step.gate {
		b.rec.gateWait(fmt.Sprintf("境界节点 %d（接取时 %d）", step.needNode, b.c.node), dt)
		b.noteSideTime(step, dt)
	}
	b.watchSide(step, now)
}

// think is one decision step; it returns true when the chain is done.
func (b *ch1Bot) think(now time.Time) bool {
	dt := now.Sub(b.lastThink)
	b.lastThink = now
	b.takeFacts(now)
	step := planCh1(ch1View{data: b.d, tutorial: b.c.tutorial, quests: b.c.questList(), node: b.c.node, done: b.done,
		skip: b.skipView(now), visited: b.visited, groups: b.c.groups})
	b.switchStep(step, now)
	b.book(step, dt, now)
	if step.kind == stepFinished {
		return true
	}
	b.watchProgress(now)
	if now.Sub(b.reportAt) >= progressEvery {
		b.reportAt = now
		b.log.Info("进度", "t", mmss(now.Sub(b.rec.start)), "step", b.stepKey, "node", b.c.node,
			"cult", fmt.Sprintf("%d/%d", b.c.cult, b.c.cultReq), "hp", fmt.Sprintf("%d/%d", b.s.st.hp, b.c.hpMax), "pos", ptM(b.s.st.pos))
	}
	if !b.s.st.alive() {
		b.dead = true
		b.respawn(now)
		return false
	}
	if b.dead {
		b.dead = false
		b.log.Info("复活", "hp", fmt.Sprintf("%d/%d", b.s.st.hp, b.c.hpMax), "pos", ptM(b.s.st.pos), "resting", b.resting)
	}
	b.trackKills(dt)
	if step.kind == stepEquip { // bag work needs no movement (and a step's move lock does not block it)
		b.equip(now)
		return false
	}
	b.drinkPotion(now)
	if b.s.castLocked(now) {
		return false
	}
	if b.dodge(now) {
		return false
	}
	b.fixLoadout(now)
	b.execute(step, now)
	return false
}

func (b *ch1Bot) switchStep(step ch1Step, now time.Time) {
	key := step.String()
	if key == b.stepKey {
		b.step = step
		return
	}
	b.log.Info("步骤", "step", key, "why", step.why, "node", b.c.node, "cult", fmt.Sprintf("%d/%d", b.c.cult, b.c.cultReq),
		"pos", ptM(b.s.st.pos), "t", mmss(now.Sub(b.rec.start)))
	b.step, b.stepKey = step, key
	b.target = 0
	b.br.mv.halt(b.s)
}

func ptM(p geom.Pt) string { return fmt.Sprintf("(%.1f,%.1f)", float64(p.X)/1000, float64(p.Y)/1000) }

// watchProgress notes the last time the character progressed.
func (b *ch1Bot) watchProgress(now time.Time) {
	sig := b.c.signature() ^ uint64(len(b.done))<<56
	if sig != b.progSig {
		b.progSig, b.progAt = sig, now
	}
}

// stuckFor is how long the character has made no progress.
func (b *ch1Bot) stuckFor(now time.Time) time.Duration { return now.Sub(b.progAt) }

func (b *ch1Bot) stall(now time.Time, why string) *ch1Stall {
	return &ch1Stall{At: now.Sub(b.rec.start), Step: b.stepKey, Why: why, LastErr: b.lastErr,
		PosMm: [2]int64{b.s.st.pos.X, b.s.st.pos.Y}, Map: b.s.st.mapID}
}

func (b *ch1Bot) noteErr(what string, now time.Time) {
	b.lastErr, b.lastErrAt = what, now
	b.log.Warn("服务端拒绝", "what", what, "step", b.stepKey, "pos", ptM(b.s.st.pos))
}

func (b *ch1Bot) handleReplies(now time.Time) {
	replies := b.c.replies
	b.c.replies = nil
	for _, r := range replies {
		if skill, ok := b.skillReq[r.requestID]; ok {
			delete(b.skillReq, r.requestID)
			b.skillWait[skill] = now.Add(skillBackoff)
			continue
		}
		cmd, mine := b.pendingAsset[r.requestID]
		logIt := true
		if mine {
			delete(b.pendingAsset, r.requestID)
			logIt = b.noteOutcome(r.op, r.ok, r.code, now)
			b.potionReply(cmd, r.ok, now)
			b.equipReplyAt(cmd, r.code, now)
		}
		if r.ok {
			if mine {
				b.log.Info("命令成功", "op", r.op, "quest", cmd.quest, "grants", r.grants, "cult", b.c.cult)
			}
			if mine && cmd.op == pb.AssetOperation_ASSET_OPERATION_QUEST_SUBMIT {
				b.submitted(cmd.quest, r, now)
			}
			continue
		}
		if mine && cmd.op == pb.AssetOperation_ASSET_OPERATION_QUEST_ACCEPT {
			if _, side := b.d.sideQuest(cmd.quest); side {
				b.skipSide(cmd.quest, "接取被拒 "+codeName(r.code), now)
			}
		}
		if r.code == pb.ErrorCode_ERROR_CODE_UNSPECIFIED && r.op != "ERROR" {
			continue
		}
		if refused(r.code) && !mine {
			continue // a refused basic attack: the session counts it
		}
		what := fmt.Sprintf("%s %s %s", r.op, codeName(r.code), cmd.quest)
		if !logIt { // a repeated refusal: kept as the last error, logged at the refuseLogGap pace
			b.lastErr, b.lastErrAt = what, now
			continue
		}
		b.noteErr(what, now)
	}
}

// submitted records a confirmed hand-in: a side quest's record, or the
// main quest's phase and reward (its cultivation push is then dropped).
func (b *ch1Bot) submitted(quest string, r ch1Reply, now time.Time) {
	b.done[quest] = true
	if _, side := b.d.sideQuest(quest); side {
		b.sideSubmitted(quest, r, now)
		return
	}
	b.rec.submitted(quest, now)
	b.rec.rewardCultivation(quest, r.cult)
	if r.cult > 0 {
		b.rec.expectQuestPush()
	}
}

// handleMenus answers each NPC menu with at most one asset command.
func (b *ch1Bot) handleMenus(now time.Time) {
	menus := b.c.menus
	b.c.menus = nil
	for _, m := range menus {
		cmd := chooseFromMenu(b.d, m, b.c.node, b.sideMenu(m, now))
		b.log.Debug("菜单", "npc", m.GetNpcId(), "quests", len(m.GetQuests()), "cmd", cmd.op.String(), "quest", cmd.quest)
		if cmd.op == pb.AssetOperation_ASSET_OPERATION_UNSPECIFIED || len(b.pendingAsset) > 0 {
			if b.step.kind == stepTalk && b.step.phase != phaseTutorial && len(b.pendingAsset) == 0 {
				b.noteMenu(m)
			}
			continue
		}
		env := assetEnvelope(b.s, cmd, m.GetNpcEntityId())
		b.pendingAsset[env.GetRequestId()] = cmd
		b.pendingAt = now
		b.s.c.send(env)
		b.log.Info("NPC 命令", "npc", m.GetNpcId(), "op", cmd.op.String(), "quest", cmd.quest, "dialogue", cmd.dialogue, "option", cmd.option)
	}
}

func (b *ch1Bot) noteMenu(m *pb.NpcServiceMenu) {
	var parts []string
	for _, q := range m.GetQuests() {
		parts = append(parts, fmt.Sprintf("%s:%s(node %d)", q.GetQuestId(), q.GetState(), q.GetRequiredNode()))
	}
	b.lastErr = fmt.Sprintf("NPC %s 菜单没有可做的任务：%v", m.GetNpcId(), parts)
}

func (b *ch1Bot) respawn(now time.Time) {
	b.br.mv.moving, b.target = false, 0
	if b.s.st.respawnableAt <= b.s.serverNowMs() && now.Sub(b.respawnAsked) > time.Second {
		b.s.requestRespawn()
		b.respawnAsked = now
	}
}

// dodge steps out of a hostile telegraph the bot stands in until its
// commit point; true while dodging.
func (b *ch1Bot) dodge(now time.Time) bool {
	nowMs := b.s.serverNowMs()
	var live []ch1Warning
	for _, w := range b.c.warnings {
		if w.commitAt > nowMs {
			live = append(live, w)
		}
	}
	b.c.warnings = live
	for _, w := range live {
		if w.shape.GetKind() == pb.ShapeKind_SHAPE_KIND_SINGLE || !shapeContains(w.shape, b.s.st.pos, dodgeMarginMm/2) {
			continue
		}
		if w.commitAt == b.dodgeUntil && b.br.mv.moving {
			b.br.mv.advance(b.s, now)
			return true
		}
		to, ok := escapePoint(w.shape, b.s.st.pos, b.e.nv.m.Standable)
		if !ok {
			return false
		}
		b.br.mv.halt(b.s)
		if b.br.mv.start(b.s, b.e.nv, to, now) {
			b.dodgeUntil = w.commitAt
			b.log.Info("躲预警", "heavy", w.heavy, "shape", w.shape.GetKind().String(), "to", ptM(to))
			return true
		}
	}
	if b.br.mv.moving && b.dodgeUntil != 0 && b.dodgeUntil > nowMs {
		b.br.mv.advance(b.s, now)
		return true
	}
	return false
}

func (b *ch1Bot) execute(step ch1Step, now time.Time) {
	switch step.kind {
	case stepWalk:
		b.walk(step, now)
	case stepObserve:
		b.observe(step, now)
	case stepTrigger:
		b.trigger(step, now)
	case stepKill:
		b.fight(step, now)
	case stepGrind:
		b.grind(step, now)
	case stepEquip:
		b.equip(now)
	case stepTalk:
		b.talk(step, now)
	case stepInteract:
		b.interact(step, now)
	}
}

// goNear walks toward p; true once within `within`.
func (b *ch1Bot) goNear(p geom.Pt, within int64, now time.Time) bool {
	mv := &b.br.mv
	if geom.Dist2(b.s.st.pos, p) <= within*within {
		mv.halt(b.s)
		return true
	}
	if mv.moving {
		if geom.Dist2(mv.goal, p) > within*within {
			mv.halt(b.s)
		} else {
			mv.advance(b.s, now)
			return false
		}
	}
	for _, q := range approachPoints(p, within) {
		if b.e.nv.m.Standable(q) && mv.start(b.s, b.e.nv, q, now) {
			return false
		}
	}
	if now.Sub(b.unreachLog) > unreachableNote {
		b.unreachLog = now
		b.lastErr = "目标不可达 " + ptM(p)
		b.log.Warn("目标不可达", "goal", ptM(p), "pos", ptM(b.s.st.pos), "step", b.stepKey)
	}
	return false
}

// approachPoints are p itself, then points on rings inside `within`.
func approachPoints(p geom.Pt, within int64) []geom.Pt {
	out := []geom.Pt{p}
	for _, f := range []float64{0.4, 0.7} {
		r := float64(within) * f
		for i := 0; i < 12; i++ {
			a := float64(i) * math.Pi / 6
			out = append(out, geom.Pt{X: p.X + int64(r*math.Cos(a)), Y: p.Y + int64(r*math.Sin(a))})
		}
	}
	return out
}

// monsterFor picks the nearest living monster that ok accepts.
func (b *ch1Bot) monsterFor(ok func(id uint64, e *entityView) bool) (uint64, bool) {
	var best uint64
	var bestD int64 = -1
	for id, e := range b.s.st.entities {
		if e.kind != pb.EntityKind_ENTITY_KIND_MONSTER || !e.alive || !ok(id, e) {
			continue
		}
		d := geom.Dist2(b.s.st.pos, e.pos)
		if bestD < 0 || d < bestD || (d == bestD && id < best) {
			best, bestD = id, d
		}
	}
	return best, bestD >= 0
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func (b *ch1Bot) fight(step ch1Step, now time.Time) {
	if b.rest(now) {
		return
	}
	id, ok := b.monsterFor(func(id uint64, e *entityView) bool {
		if len(step.templates) > 0 && !contains(step.templates, b.c.tmpl[id]) {
			return false
		}
		if step.personal && !b.c.personal[id] {
			return false
		}
		return !step.hasPos || geom.Dist2(e.pos, step.pos) <= killLeashMm*killLeashMm
	})
	if !ok {
		if step.personal { // the unit appears only while the bot stands in its trigger circle (P2-A20)
			b.enterCircle("personal:"+step.quest, step.pos, step.withinMm, personalWait, now)
		} else if step.hasPos {
			b.goNear(step.pos, anchorWaitMm, now)
		}
		return
	}
	b.engage(id, step.basicOnly, step.useSkill, now)
}

// restDecision is the resting state after seeing hp: start below the
// threshold, stop once back at the resume share, otherwise unchanged.
func restDecision(hp, hpMax, below, until int64, resting bool) bool {
	switch {
	case hp*100 < hpMax*below:
		return true
	case hp*100 >= hpMax*until:
		return false
	}
	return resting
}

func normalRank(r pb.MonsterRank) bool { return r <= pb.MonsterRank_MONSTER_RANK_NORMAL_HEAVY }

func (b *ch1Bot) grind(step ch1Step, now time.Time) {
	if b.rest(now) || b.restock(now) {
		return
	}
	id, ok := b.monsterFor(func(id uint64, e *entityView) bool {
		return normalRank(b.c.rank[id]) && !b.d.tutorialMonsters[b.c.tmpl[id]] && !b.d.grindAvoided(b.c.tmpl[id], e.pos) &&
			geom.Dist2(b.s.st.pos, e.pos) <= grindAggroMm*grindAggroMm
	})
	if ok {
		b.engage(id, false, false, now)
		return
	}
	if b.e.nv == nil { // offline tests run without a map
		return
	}
	circles := b.e.nv.m.SpawnCircles()
	anchor := b.s.st.pos
	if step.hasPos {
		anchor = step.pos
	}
	sort.Slice(circles, func(i, j int) bool {
		return geom.Dist2(circles[i].Center, anchor) < geom.Dist2(circles[j].Center, anchor)
	})
	var near []geom.Pt
	for _, c := range circles {
		if c.Enabled && !b.d.avoidCircle[c.ID] && len(near) < grindRoamCount {
			near = append(near, c.Center)
		}
	}
	if len(near) == 0 {
		return
	}
	if b.goNear(near[b.roam%len(near)], anchorWaitMm, now) {
		b.roam++
	}
}

// engage closes in on monster id and attacks it: a ready class skill
// first (unless the step allows only the basic attack), else the basic
// attack at its own pace.
func (b *ch1Bot) engage(id uint64, basicOnly, leadSkill bool, now time.Time) {
	m := b.s.castTarget(id)
	if m == nil {
		b.target, b.br.target = 0, 0
		return
	}
	b.target = id
	if _, ok := b.c.engaged[id]; !ok {
		b.c.engaged[id] = now
	}
	reach := max(b.s.st.basicRange-attackMarginMm, 500)
	if geom.Dist2(b.s.st.pos, m.pos) > reach*reach {
		mv := &b.br.mv
		if mv.moving && geom.Dist2(mv.goal, m.pos) > repathMoveMm*repathMoveMm {
			mv.halt(b.s)
		}
		mv.advance(b.s, now)
		if !mv.moving {
			mv.start(b.s, b.e.nv, m.pos, now)
		}
		return
	}
	b.br.mv.halt(b.s)
	if !basicOnly && b.castSkill(id, m.pos, now) {
		return
	}
	_ = leadSkill // the skill step simply prefers skills, which castSkill already does
	b.br.attack(b.s, id)
}

// castSkill submits the first ready equipped class skill on the target.
func (b *ch1Bot) castSkill(id uint64, at geom.Pt, now time.Time) bool {
	if len(b.s.pendingCast) > 0 || now.Before(b.s.retryAt) {
		return false
	}
	for _, sk := range b.c.equipped {
		disp := b.c.skills[sk]
		if sk == "" || sk == b.s.st.basicSkill || disp == nil || now.Before(b.skillWait[sk]) {
			continue
		}
		if mvk := disp.GetMovement(); mvk != pb.SkillMovement_SKILL_MOVEMENT_NONE && mvk != pb.SkillMovement_SKILL_MOVEMENT_UNSPECIFIED {
			continue // displacement skills would void the bot's predicted position
		}
		if b.s.st.readyAt[sk]+castMarginMs > b.s.serverNowMs() {
			continue
		}
		if !withinCastReach(b.s.st.pos, at, int64(disp.GetRangeMm())) {
			continue
		}
		rid := b.s.submitSkillAt(sk, id, at, int64(disp.GetRangeMm()))
		b.skillReq[rid] = sk
		return true
	}
	return false
}

// submitSkillAt is submitSkill with the ground point and facing filled in
// (what the client sends for a targeted cast); it returns the request ID.
func (s *session) submitSkillAt(skill string, target uint64, at geom.Pt, rangeMm int64) string {
	s.castSeq++
	s.pendingCast[s.castSeq] = time.Now()
	rid := requestID()
	s.castReq[rid] = s.castSeq
	s.noteCast(rid, s.newCastCtx(castPathSubmitAt, skill, target, rangeMm))
	s.c.send(&pb.Envelope{RequestId: rid, Payload: &pb.Envelope_SkillSubmit{SkillSubmit: &pb.SkillSubmit{
		CastSeq: s.castSeq, SkillId: skill, TargetEntityId: target, TargetPosition: vec(at),
		Facing: &pb.Direction{AngleMdeg: facing(s.st.pos, at)}}}})
	return rid
}

func (b *ch1Bot) assetBusy(now time.Time) bool {
	if len(b.pendingAsset) > 0 && now.Sub(b.pendingAt) > assetWait {
		b.noteErr("资产命令无回音", now)
		b.pendingAsset = map[string]menuCmd{}
	}
	return len(b.pendingAsset) > 0
}

func (b *ch1Bot) equip(now time.Time) {
	if b.assetBusy(now) {
		return
	}
	it := equipCandidate(b.c.items)
	if it == nil && b.pickUp(now) {
		return
	}
	if it == nil {
		if now.Sub(b.viewAt) > viewGap {
			var seen []string
			for _, x := range b.c.items {
				seen = append(seen, fmt.Sprintf("%s slot=%q loc=%s pend=%q", x.GetTemplateId(), x.GetSlotId(), x.GetLocation(), x.GetPendingRequestId()))
			}
			b.lastErr = fmt.Sprintf("背包里没有可穿的装备：%v", seen)
			b.log.Info("背包", "items", seen)
			b.viewAt = now
			b.s.c.send(&pb.Envelope{RequestId: requestID(), Payload: &pb.Envelope_AssetViewRequest{AssetViewRequest: &pb.AssetViewRequest{
				Kinds: []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_CONTAINERS}}}})
		}
		return
	}
	if b.waitingToEquip(now) {
		return
	}
	// Out of combat as far as the server said (it refuses WORLD_IN_COMBAT
	// otherwise); a stale combat flag is retried at a slower pace.
	gap := requestGap
	if b.c.inCombatAt(b.s.serverNowMs()) {
		if b.settleCombat(now) {
			return
		}
		gap = viewGap
	}
	if now.Sub(b.equipAt) < gap {
		return
	}
	b.equipAt = now
	env := equipEnvelope(b.s, it)
	b.pendingAsset[env.GetRequestId()] = menuCmd{op: pb.AssetOperation_ASSET_OPERATION_ITEM_EQUIP, quest: it.GetTemplateId()}
	b.pendingAt = now
	b.s.c.send(env)
	b.log.Info("穿戴", "template", it.GetTemplateId(), "slot", it.GetSlotId())
}

// pickUp walks to the bot's own ground drop and picks it up; true while
// there is one.
func (b *ch1Bot) pickUp(now time.Time) bool {
	g := b.c.ownDrop(b.s.st.pos)
	if g == nil {
		return false
	}
	reach := max(b.c.pickupMm-pickupMarginMm, pickupMarginMm)
	if b.s.castLocked(now) || !b.goNear(toPt(g.GetPosition()), reach, now) || now.Sub(b.pickupAt) < requestGap {
		return true
	}
	b.pickupAt = now
	rid := requestID()
	b.pendingAsset[rid] = menuCmd{op: pb.AssetOperation_ASSET_OPERATION_PICKUP, quest: g.GetTemplateId()}
	b.pendingAt = now
	b.s.c.send(&pb.Envelope{RequestId: rid, Payload: &pb.Envelope_PickupRequest{PickupRequest: &pb.PickupRequest{DropIds: []string{g.GetDropId()}}}})
	b.log.Info("拾取", "template", g.GetTemplateId(), "drop", g.GetDropId())
	return true
}

// settleCombat ends a combat state the way a player does before changing
// gear: fight back whatever keeps hitting, else walk off to the nearest
// respawn point. True while it is doing so.
func (b *ch1Bot) settleCombat(now time.Time) bool {
	if b.s.castLocked(now) {
		return true
	}
	if v := b.s.st.entities[b.c.hitBy]; v != nil && v.alive && now.Sub(b.c.hitAt) < combatHitMemory {
		b.engage(b.c.hitBy, true, false, now)
		return true
	}
	if b.e.nv == nil { // offline tests run without a map
		return false
	}
	var best geom.Pt
	var bestD int64 = -1
	for _, r := range b.e.nv.m.RespawnPoints() {
		if d := geom.Dist2(b.s.st.pos, r.Center); bestD < 0 || d < bestD {
			best, bestD = r.Center, d
		}
	}
	if bestD < 0 {
		return false
	}
	return !b.goNear(best, arriveMm, now)
}

func (b *ch1Bot) talk(step ch1Step, now time.Time) {
	ent := b.c.npcEntity[step.npc]
	pos, has := step.pos, step.hasPos
	if v := b.s.st.entities[ent]; ent != 0 && v != nil {
		pos, has = v.pos, true
	}
	if !has {
		b.lastErr = "不知道 NPC 位置 " + step.npc
		return
	}
	if !b.goNear(pos, b.d.talkReachMm, now) || b.assetBusy(now) {
		return
	}
	if ent == 0 || b.s.st.entities[ent] == nil {
		b.lastErr = "NPC 不在视野内 " + step.npc
		return
	}
	if now.Sub(b.menuAt) < requestGap {
		return
	}
	b.menuAt = now
	b.s.c.send(&pb.Envelope{RequestId: requestID(), Payload: &pb.Envelope_NpcServiceOpen{NpcServiceOpen: &pb.NpcServiceOpen{NpcEntityId: ent}}})
}

func (b *ch1Bot) interact(step ch1Step, now time.Time) {
	if !step.hasPos {
		b.lastErr = "交互点没有位置 " + step.marker
		return
	}
	within := int64(arriveMm)
	if mk, ok := b.d.markers[step.marker]; ok && mk.RadiusMM > 0 {
		within = max(mk.RadiusMM-interactMarginM, 300)
	}
	if !b.goNear(step.pos, within, now) || now.Sub(b.interactAt) < requestGap {
		return
	}
	b.interactAt = now
	b.s.c.send(&pb.Envelope{RequestId: requestID(), Payload: &pb.Envelope_InteractRequest{InteractRequest: &pb.InteractRequest{MarkerId: step.marker}}})
}

// fixLoadout puts unlocked class skills into empty active slots, as a
// player does in the skill page when a node unlocks a skill.
func (b *ch1Bot) fixLoadout(now time.Time) {
	if now.Sub(b.loadoutAt) < loadoutGap || len(b.c.equipped) == 0 || b.assetBusy(now) {
		return
	}
	next, changed := fillLoadout(b.c.equipped, b.c.skills, b.s.st.basicSkill)
	if !changed {
		return
	}
	b.loadoutAt = now
	ac := &pb.AssetCommand{RequestId: requestID(), Operation: pb.AssetOperation_ASSET_OPERATION_SKILL_LOADOUT_SET,
		ConfigHashSeen: b.s.configHash, ClientBuild: b.s.cfg.build,
		Body: &pb.AssetCommand_SkillLoadoutSet{SkillLoadoutSet: &pb.SkillLoadoutSet{EquippedSkillIds: next}}}
	b.pendingAsset[ac.GetRequestId()] = menuCmd{op: ac.GetOperation()}
	b.pendingAt = now
	b.s.c.send(&pb.Envelope{RequestId: ac.GetRequestId(), Payload: &pb.Envelope_AssetCommand{AssetCommand: ac}})
	b.log.Info("技能装配", "slots", next)
}

// fillLoadout fills empty slots with known, unequipped non-basic skills.
func fillLoadout(equipped []string, skills map[string]*pb.SkillDisplay, basic string) ([]string, bool) {
	var spare []string
	for id := range skills {
		if id != basic && !contains(equipped, id) {
			spare = append(spare, id)
		}
	}
	sort.Strings(spare)
	next := append([]string(nil), equipped...)
	changed := false
	for i, id := range next {
		if id == "" && len(spare) > 0 {
			next[i], spare, changed = spare[0], spare[1:], true
		}
	}
	return next, changed
}
