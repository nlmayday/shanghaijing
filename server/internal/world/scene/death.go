package scene

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/death"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// respawnPoints is the map's respawn point query (mapdata.Map implements
// it); a terrain without it has none.
type respawnPoints interface{ RespawnPoints() []mapdata.Spot }

// DeathErrors counts deaths the state machine refused (never expected).
func (s *Scene) DeathErrors() uint64 { return s.deathErrs }

// lethal locks the target of a settlement that brought its HP to zero
// (A11 sets Lethal; the death decision is here): it is no longer alive, so
// every later hit, move and skill this tick is refused, and a second lethal
// hit makes no second death.
func (s *Scene) lethal(d *resolve.Detail) {
	tgt, ok := s.ents.Get(d.Target)
	if !ok || tgt.Combat.HP > 0 {
		return
	}
	death.Lock(tgt, d.Attacker, d.EventID, s.at)
}

// deaths is the death phase: every entity locked this tick finishes its
// death — its cast ends, its shields and DOTs go, players become
// RESPAWNABLE, everyone who sees it gets EntityDied (the player's own copy
// names its respawn point) — and dead monsters leave the map, so their
// pool schedules the replacement (no corpse is kept).
func (s *Scene) deaths(t zone.Tick) {
	s.resetDummies(t)
	s.dead = s.dead[:0]
	for _, e := range s.ents.All() {
		if e.Life != entity.LifeDyingLocked {
			continue
		}
		if s.cfg.Skills != nil {
			if o, ok := s.cfg.Skills.Abort(e); ok {
				s.resolved(t, e, o)
			}
		}
		// Each status by its on_death (05 §7.0.1). Ended handler instances
		// get OnExpire(DEATH), which only cleans up (ISS-271③).
		s.ended(t, e, e.Combat.ClearOnDeath(s.statusParams(), s.fight.ended[:0]), api.EndDeath)
		s.effectsChanged(e)
		s.channelOnDeath(t, e)
		s.forgetTarget(e.ID)
		s.autoTargetDied(t, e)
		key := ""
		if e.Kind == entity.Player {
			if sp, ok := s.nearestRespawn(e.Move.Pos()); ok {
				key = sp.NameKey
			}
		}
		if err := death.Settle(e, t.At, key); err != nil {
			s.deathErrs++
			continue
		}
		if e.Kind == entity.Player {
			s.stopCombat(t, e) // death ends combat (ISS-305②)
			s.closeRecastsOnDeath(t, e)
		}
		s.endAreasOf(e.ID, true)
		s.announceDeath(t, e)
		if e.Kind == entity.Monster {
			s.monsterDied(t, e)
			s.dead = append(s.dead, e.ID)
		}
	}
	for _, id := range s.dead {
		s.ents.Remove(id)
		s.gone = append(s.gone, wsync.Gone{ID: id, Reason: pb.LeaveReason_LEAVE_REASON_DIED})
	}
	s.lootStep(t)
}

// monsterDied settles dead monster e: a personal quest unit hands its
// owner a KILL fact and settles nothing (P2-A20); any other monster goes
// to the kill settlement and its affix's on-death effect.
func (s *Scene) monsterDied(t zone.Tick, e *entity.Entity) {
	if e.OnlyFor != 0 {
		s.personalDied(t, e)
		return
	}
	s.lootDied(t, e)
	s.affixOnDeath(t, e)
}

func (s *Scene) announceDeath(t zone.Tick, e *entity.Entity) {
	msg := func(key string) *pb.WorldEvent {
		return &pb.WorldEvent{Event: &pb.WorldEvent_EntityDied{EntityDied: &pb.EntityDied{EntityId: uint64(e.ID),
			KillerEntityId: uint64(e.Death.Killer), RootEventId: e.Death.Root, LifeState: wsync.LifeOf(e),
			RespawnableAtUnixMs: int64(e.Death.RespawnableAt), RespawnPointNameKey: key}}}
	}
	if e.Kind != entity.Player {
		s.Emit(t, wsync.Event{Subject: e.ID, Msg: msg("")})
		return
	}
	s.Emit(t, wsync.Event{Subject: e.ID, Private: true, Msg: msg(e.Death.PointKey)})
	s.Emit(t, wsync.Event{Subject: e.ID, Others: true, Msg: msg("")})
}

// nearestRespawn is the map's respawn point nearest to p (the first in
// source order on ties).
func (s *Scene) nearestRespawn(p geom.Pt) (mapdata.Spot, bool) {
	rp, ok := s.terrain.(respawnPoints)
	if !ok {
		return mapdata.Spot{}, false
	}
	var best mapdata.Spot
	found := false
	for _, sp := range rp.RespawnPoints() {
		if !found || geom.Dist2(sp.Center, p) < geom.Dist2(best.Center, p) {
			best, found = sp, true
		}
	}
	return best, found
}

// lifeCommand handles RespawnRequest; it reports whether cmd was one.
func (s *Scene) lifeCommand(t zone.Tick, cmd *port.Command, e *entity.Entity) bool {
	if cmd.Envelope.GetRespawnRequest() == nil {
		return false
	}
	if code := s.respawn(t, cmd, e); code != 0 {
		s.reply(t, cmd, e, code)
	}
	return true
}

// respawn brings a RESPAWNABLE player back at the map's nearest respawn
// point with the configured share of HP and MP (12 §10 第一句): the
// result goes to the player only, onlookers who still see it get
// EntityRespawned; those who no longer do see it leave.
func (s *Scene) respawn(t zone.Tick, cmd *port.Command, e *entity.Entity) pb.ErrorCode {
	switch {
	case e.Alive:
		return pb.ErrorCode_ERROR_CODE_RESPAWN_NOT_DEAD
	case e.Life != entity.LifeRespawnable || t.At < e.Death.RespawnableAt:
		return pb.ErrorCode_ERROR_CODE_RESPAWN_NOT_READY
	case s.cfg.TestRange:
		return s.respawnInRange(t, cmd, e)
	case s.cfg.Respawn == nil:
		return pb.ErrorCode_ERROR_CODE_INTERNAL
	}
	sp, ok := s.nearestRespawn(e.Move.Pos())
	if !ok {
		return pb.ErrorCode_ERROR_CODE_INTERNAL
	}
	hpMax, _ := e.Stats.Get(attr.StatHPMax)
	mpMax, _ := e.Stats.Get(attr.StatMPMax)
	s.stopCombat(t, e) // a session reopened while dead ends here, not silently (ISS-305②)
	if err := death.Respawn(*s.cfg.Respawn, e, hpMax, mpMax); err != nil {
		s.deathErrs++
		return pb.ErrorCode_ERROR_CODE_INTERNAL
	}
	s.revived(t, cmd, e, s.standAt(e.Character, sp.Center, mapdata.Spot{}, snapRespawn), hpMax, mpMax)
	return 0
}

// revived puts a player brought back to life at p and tells it (the
// result to the player only) and its onlookers.
func (s *Scene) revived(t zone.Tick, cmd *port.Command, e *entity.Entity, p geom.Pt, hpMax, mpMax int64) {
	s.placeClaimed(e, p)
	s.syncPassives(t, e) // death emptied the container (P1-A17 follow-up ①)
	pos, facing := &pb.Vec2{XMm: int32(p.X), YMm: int32(p.Y)}, &pb.Direction{AngleMdeg: e.Move.Facing()}
	if s.cfg.Downlink != nil && e.Conn != "" {
		_ = s.cfg.Downlink.Send(e.Conn, port.Outbound{Envelope: &pb.Envelope{RequestId: cmd.Envelope.GetRequestId(), ServerTick: t.Seq,
			Payload: &pb.Envelope_RespawnResult{RespawnResult: &pb.RespawnResult{Position: pos, Facing: facing, Hp: e.Combat.HP,
				HpMax: hpMax, Mp: e.Combat.MP, MpMax: mpMax, LifeState: pb.LifeState_LIFE_STATE_ALIVE}}}})
	}
	s.Emit(t, wsync.Event{Subject: e.ID, Others: true, SeenOnly: true, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_EntityRespawned{
		EntityRespawned: &pb.EntityRespawned{EntityId: uint64(e.ID), Position: pos, Facing: facing, Hp: e.Combat.HP, HpMax: hpMax}}}})
}
