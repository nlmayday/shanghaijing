package main

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// statMoveSpeed is the attribute ID of the authoritative move speed in
// mm/s (02_requirements/05 §2.1).
const statMoveSpeed = "MOVE_SPEED"

// entityView is what the bot knows of another entity.
type entityView struct {
	kind  pb.EntityKind
	pos   geom.Pt
	hp    int64
	alive bool
	// dropped: a cast at it was refused as an invalid target (dropTarget).
	dropped bool
	// template is the monster or NPC template ID.
	template string
}

// worldState is the bot's copy of the authoritative state it was sent. The
// bot never computes damage or outcomes; it only reads them (AGENTS.md §4).
type worldState struct {
	self          uint64
	pos           geom.Pt
	speed         int64
	hp            int64
	life          pb.LifeState
	respawnableAt int64
	classID       string
	basicSkill    string
	basicRange    int64
	tick          uint64
	tickHz        uint32
	mapID         string
	mapHash       string
	locked        bool
	// readyAt is each skill's cooldown end, server Unix ms.
	readyAt map[string]int64
	// cooldownMs is each skill's base cooldown (SkillDisplay.cooldown_ms);
	// lockEnd is the recovery end of the bot's latest own cast (server Unix
	// ms): no cast goes out before it, the server would hold it in its
	// input buffer (DEC-2026-150) and refuse it later against a stale view.
	cooldownMs map[string]int64
	lockEnd    int64
	entities   map[uint64]*entityView
	// left is why recently gone entities left the view (EntityLeft.reason),
	// for refusal classification only; at most maxLeftRecords entries.
	left map[uint64]pb.LeaveReason
}

// maxLeftRecords bounds worldState.left; when full it starts over.
const maxLeftRecords = 512

// noteLeft records why id left the view.
func (s *worldState) noteLeft(id uint64, r pb.LeaveReason) {
	if s.left == nil || len(s.left) >= maxLeftRecords {
		s.left = make(map[uint64]pb.LeaveReason, maxLeftRecords)
	}
	s.left[id] = r
}

func toPt(v *pb.Vec2) geom.Pt { return geom.Pt{X: int64(v.GetXMm()), Y: int64(v.GetYMm())} }

func (s *worldState) applySnapshot(w *pb.WorldSnapshot, tick uint64) {
	self := w.GetSelf()
	*s = worldState{self: self.GetEntityId(), pos: toPt(self.GetPosition()), hp: self.GetHp(),
		life: self.GetLifeState(), respawnableAt: self.GetRespawnableAtUnixMs(), basicSkill: self.GetBasicAttackSkillId(), classID: self.GetClassId(),
		tick: tick, tickHz: w.GetTickHz(), mapID: w.GetMapId(), mapHash: w.GetMapContentHash(),
		locked: len(self.GetMoveLocks()) > 0, readyAt: map[string]int64{}, cooldownMs: map[string]int64{}, entities: map[uint64]*entityView{}}
	s.applyStats(self.GetStats())
	for _, sk := range self.GetSkills() {
		s.cooldownMs[sk.GetSkillId()] = int64(sk.GetCooldownMs())
		if sk.GetSkillId() == s.basicSkill {
			s.basicRange = int64(sk.GetRangeMm())
		}
	}
	for _, c := range self.GetCooldowns() {
		s.readyAt[c.GetSkillId()] = c.GetReadyAtUnixMs()
	}
	for _, e := range w.GetVisible() {
		s.enter(e)
	}
}

func (s *worldState) applyStats(stats []*pb.StatEntry) {
	for _, st := range stats {
		if st.GetStatId() == statMoveSpeed {
			s.speed = st.GetValue()
		}
	}
}

func (s *worldState) enter(e *pb.EntityAppearance) {
	delete(s.left, e.GetRef().GetEntityId())
	alive := e.GetLifeState() == pb.LifeState_LIFE_STATE_ALIVE || e.GetLifeState() == pb.LifeState_LIFE_STATE_UNSPECIFIED
	if e.GetHpMax() > 0 && e.GetHp() <= 0 {
		alive = false // shown with 0 HP: dead, not a target
	}
	s.entities[e.GetRef().GetEntityId()] = &entityView{kind: e.GetRef().GetKind(), pos: toPt(e.GetMove().GetPosition()),
		hp: e.GetHp(), alive: alive,
		template: e.GetTemplateId()}
}

// applyTick applies one WorldTickUpdate and returns its correction, if any.
func (s *worldState) applyTick(u *pb.WorldTickUpdate, tick uint64) *pb.PositionCorrection {
	s.tick = tick
	for _, e := range u.GetEntered() {
		s.enter(e)
	}
	for _, l := range u.GetLeft() {
		delete(s.entities, l.GetEntityId())
		s.noteLeft(l.GetEntityId(), l.GetReason())
	}
	for _, m := range u.GetMoves() {
		if e := s.entities[m.GetEntityId()]; e != nil {
			e.pos = toPt(m.GetPosition())
		}
	}
	for _, ev := range u.GetEvents() {
		s.applyEvent(ev)
	}
	if c := u.GetCorrection(); c != nil {
		s.pos = toPt(c.GetPosition())
		return c
	}
	return nil
}

func (s *worldState) applyEvent(ev *pb.WorldEvent) {
	switch e := ev.GetEvent().(type) {
	case *pb.WorldEvent_DamageDealt:
		if v := s.entities[e.DamageDealt.GetTargetEntityId()]; v != nil {
			v.hp = e.DamageDealt.GetTargetHpAfter()
			if v.hp <= 0 || e.DamageDealt.GetLethal() {
				v.alive = false // the killing blow: switch target now, EntityDied may come later
			}
		}
		if e.DamageDealt.GetTargetEntityId() == s.self {
			s.hp = e.DamageDealt.GetTargetHpAfter()
		}
	case *pb.WorldEvent_EntityDied:
		if e.EntityDied.GetEntityId() == s.self {
			s.life = e.EntityDied.GetLifeState()
			if s.life == pb.LifeState_LIFE_STATE_UNSPECIFIED || s.life == pb.LifeState_LIFE_STATE_ALIVE {
				s.life = pb.LifeState_LIFE_STATE_RESPAWNABLE
			}
			s.respawnableAt = e.EntityDied.GetRespawnableAtUnixMs()
		} else if v := s.entities[e.EntityDied.GetEntityId()]; v != nil {
			v.alive = false
		}
	case *pb.WorldEvent_EntityRespawned:
		if v := s.entities[e.EntityRespawned.GetEntityId()]; v != nil {
			v.alive, v.pos, v.hp = true, toPt(e.EntityRespawned.GetPosition()), e.EntityRespawned.GetHp()
		}
	case *pb.WorldEvent_CastStarted:
		s.applyOwnCast(e.CastStarted)
	case *pb.WorldEvent_CooldownSync:
		for _, c := range e.CooldownSync.GetCooldowns() {
			s.readyAt[c.GetSkillId()] = c.GetReadyAtUnixMs()
		}
	case *pb.WorldEvent_AttributesSync:
		s.applyStats(e.AttributesSync.GetStats())
	case *pb.WorldEvent_MoveLockSync:
		s.locked = len(e.MoveLockSync.GetReasons()) > 0
	case *pb.WorldEvent_ResourceSync:
		if e.ResourceSync.GetEntityId() == s.self {
			s.hp = e.ResourceSync.GetHp()
		}
	}
}

// dropTarget stops treating entity id as a target (the server refused it
// as a cast target); a respawn or a fresh appearance brings it back.
func (s *worldState) dropTarget(id uint64) {
	if v := s.entities[id]; v != nil {
		v.alive, v.dropped = false, true
	}
}

func (s *worldState) applyRespawn(r *pb.RespawnResult) {
	s.pos, s.hp, s.life = toPt(r.GetPosition()), r.GetHp(), r.GetLifeState()
	if s.life == pb.LifeState_LIFE_STATE_UNSPECIFIED {
		s.life = pb.LifeState_LIFE_STATE_ALIVE
	}
}

func (s *worldState) alive() bool { return s.self != 0 && s.life == pb.LifeState_LIFE_STATE_ALIVE }

// nearestMonster is the closest living monster (ties by lower ID).
func (s *worldState) nearestMonster() (uint64, bool) { return s.nearestMonsterExcept(nil) }

// nearestMonsterExcept is nearestMonster skipping the templates in skip.
func (s *worldState) nearestMonsterExcept(skip map[string]bool) (uint64, bool) {
	var best uint64
	var bestD int64 = -1
	for id, e := range s.entities {
		if e.kind != pb.EntityKind_ENTITY_KIND_MONSTER || !e.alive || skip[e.template] {
			continue
		}
		d := geom.Dist2(s.pos, e.pos)
		if bestD < 0 || d < bestD || (d == bestD && id < best) {
			best, bestD = id, d
		}
	}
	return best, bestD >= 0
}

// isRejection reports the correction reasons that count as violations;
// LAG, DRIFT and server placements do not (SEC-004, A04/A05).
func isRejection(r pb.CorrectionReason) bool {
	switch r {
	case pb.CorrectionReason_CORRECTION_REASON_BUDGET, pb.CorrectionReason_CORRECTION_REASON_JUMP,
		pb.CorrectionReason_CORRECTION_REASON_BLOCKED, pb.CorrectionReason_CORRECTION_REASON_OUT_OF_BOUNDS:
		return true
	}
	return false
}

// applyOwnCast notes the bot's own cast: the skill is on cooldown from the
// cast start (commit time minus commit_at_ms) for its cooldown_ms, and the
// bot is action-locked until the recovery end. A later CooldownSync
// replaces the cooldown estimate with the server's.
func (s *worldState) applyOwnCast(cs *pb.CastStarted) {
	if cs.GetCasterEntityId() != s.self {
		return
	}
	start := cs.GetCommitAtUnixMs() - int64(cs.GetCommitAtMs())
	if ready := start + s.cooldownMs[cs.GetSkillId()]; ready > s.readyAt[cs.GetSkillId()] {
		s.readyAt[cs.GetSkillId()] = ready
	}
	s.lockEnd = max(cs.GetRecoveryEndUnixMs(), cs.GetCommitAtUnixMs())
}

// skillReady reports whether a cast of skill sent at nowMs (server Unix ms)
// finds the skill off cooldown and the bot out of recovery, with the bot's
// castMarginMs slack past both ends.
func (s *worldState) skillReady(skill string, nowMs int64) bool {
	return nowMs >= s.lockEnd+castMarginMs && nowMs >= s.readyAt[skill]+castMarginMs
}
