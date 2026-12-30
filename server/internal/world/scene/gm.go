package scene

import (
	"fmt"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/attrs"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// GM debug commands on the map loop (P1-D07). Everything a GM session
// touches records the session in Entity.GMDebug: its settlements carry the
// test mark, and EndGMSession undoes the session's state (DEC-2026-106①).

// AddGM adds an entity a GM session made (monster, dummy) and returns it.
// It stays GM-spawned after the session ends (ISS-411): its kill
// settlements are test settlements and DespawnGM may remove it.
func (s *Scene) AddGM(t zone.Tick, e entity.Entity, session string) (*entity.Entity, error) {
	s.begin(t)
	e.GMDebug, e.GMSpawned = session, true
	p, err := s.ents.Add(e)
	if err != nil {
		return nil, fmt.Errorf("scene: gm add: %w", err)
	}
	return p, nil
}

// Standable reports whether p is a legal place to stand on the map.
func (s *Scene) Standable(p geom.Pt) bool {
	sz := s.terrain.Size()
	return p.X >= 0 && p.Y >= 0 && p.X <= sz.X && p.Y <= sz.Y && s.terrain.Standable(p)
}

// Teleport puts e at p (server initiative, no budget charge; a player's
// old intents are dropped until it claims from p) and tells a player with
// a TELEPORT correction; an unstandable p is
// GM_DESTINATION_BLOCKED.
func (s *Scene) Teleport(t zone.Tick, e *entity.Entity, p geom.Pt) pb.ErrorCode {
	s.begin(t)
	if !s.Standable(p) {
		return pb.ErrorCode_ERROR_CODE_GM_DESTINATION_BLOCKED
	}
	s.placeClaimed(e, p)
	if e.Kind == entity.Player {
		s.gmCorr = append(s.gmCorr, wsync.Correction{Entity: e.ID, Msg: &pb.PositionCorrection{
			Position: &pb.Vec2{XMm: int32(p.X), YMm: int32(p.Y)}, Facing: &pb.Direction{AngleMdeg: e.Move.Facing()},
			Reason: pb.CorrectionReason_CORRECTION_REASON_TELEPORT, ServerTick: t.Seq}})
	}
	return 0
}

// SetGMAttributes puts the GM attribute provider of session on e (each
// entry a fixed source of its stat; replace drops earlier ones) and
// recomputes the panel at once from all sources (rule A1, never reversed).
func (s *Scene) SetGMAttributes(t zone.Tick, e *entity.Entity, session string, stats []attr.Source, replace bool) error {
	s.begin(t)
	var cur []attr.Source
	if !replace {
		for _, p := range e.Attrs.Providers() {
			if g, ok := p.(attrs.GM); ok {
				cur = append(cur, g.Sources...)
			}
		}
	}
	merged := mergeSources(cur, stats)
	if len(merged) == 0 {
		e.Attrs.Drop(attrs.GMKey)
	} else {
		e.Attrs.Put(attrs.GM{Sources: merged})
		e.GMDebug = session
	}
	return s.recompute(t, e)
}

// mergeSources replaces earlier sources of the same ID.
func mergeSources(cur, add []attr.Source) []attr.Source {
	out := append([]attr.Source(nil), cur...)
	for _, a := range add {
		replaced := false
		for i := range out {
			if out[i].ID == a.ID {
				out[i], replaced = a, true
			}
		}
		if !replaced {
			out = append(out, a)
		}
	}
	return out
}

// recompute refreshes e's panel now and tells a player what changed.
func (s *Scene) recompute(t zone.Tick, e *entity.Entity) error {
	if s.attrs == nil || !e.Attrs.Dirty() {
		return nil
	}
	if err := s.recomputePanel(t, e, false); err != nil {
		return fmt.Errorf("scene: recompute: %w", err)
	}
	return nil
}

// ClearCooldowns ends every cooldown of e; a player gets CooldownSync with
// the skills ready now.
func (s *Scene) ClearCooldowns(t zone.Tick, e *entity.Entity) {
	s.begin(t)
	msg := &pb.CooldownSync{}
	for _, cd := range e.Combat.Cooldowns {
		msg.Cooldowns = append(msg.Cooldowns, &pb.CooldownEntry{SkillId: cd.Skill, ReadyAtUnixMs: int64(t.At)})
	}
	e.Combat.Cooldowns = e.Combat.Cooldowns[:0]
	e.BasicReady = 0
	if e.Kind == entity.Player {
		s.Emit(t, wsync.Event{Subject: e.ID, Private: true, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_CooldownSync{CooldownSync: msg}}})
	}
}

// SetInvincible switches GM invincibility of e (hits settle and log, no
// HP is lost).
func (s *Scene) SetInvincible(e *entity.Entity, session string, on bool) {
	e.Invincible = on
	if on {
		e.GMDebug = session
	}
}

// endGMState undoes session's invincibility and attribute override on
// every entity and drops the GM permission it gave players.
func (s *Scene) endGMState(t zone.Tick, session string) {
	for _, e := range s.ents.All() {
		if e.GMDebug != session {
			continue
		}
		e.Invincible, e.GMDebug = false, ""
		if e.Kind == entity.Player {
			e.GMSession = false
		}
		if e.Attrs.Drop(attrs.GMKey) {
			_ = s.recompute(t, e)
		}
	}
}

// gmMarked reports whether e's records carry the test mark: GM debug state,
// or a test account's player (P2-B17, DEC-2026-151①).
func gmMarked(e *entity.Entity) bool {
	return e != nil && (e.GMDebug != "" || e.Skills.Debug.Open() || e.Profile.TestAccount)
}

// DespawnGM takes GM-spawned e off the map (ISS-411①): no death, no kill
// settlement, no drop, no cultivation; its fight and contribution are
// forgotten, its cast and areas end, attacks on it stop, and everyone sees
// it leave as DESPAWNED. Anything not GM-spawned is PERMISSION_DENIED; one
// already dying settles as a death (WORLD_NOT_IN_MAP).
func (s *Scene) DespawnGM(t zone.Tick, e *entity.Entity) pb.ErrorCode {
	s.begin(t)
	if !e.GMSpawned {
		return pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED
	}
	if !e.Alive || e.Life == entity.LifeDyingLocked {
		return pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP
	}
	if s.cfg.Loot != nil && e.Kind == entity.Monster {
		s.contributionReset(e)
		s.cfg.Loot.Fights().Forget(uint64(e.ID))
	}
	s.phantomsGone(e)
	s.personalDespawn(t, e.ID) // the common despawn path (cast, areas, auto attacks, hit counts)
	return 0
}
