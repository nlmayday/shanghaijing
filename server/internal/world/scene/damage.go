package scene

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/hit"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/session"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/status"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Telemetry events of damage and the combat state (06_data/03 §4).
const (
	eventDamage         = "combat.damage.applied"
	eventSessionStarted = "combat.session.started"
	eventSessionEnded   = "combat.session.ended"
	// endOutOfCombat is the end_reason of a session that timed out.
	endOutOfCombat = "OUT_OF_COMBAT"
	// endDeath is the end_reason of a session the player's death ended
	// (06_data/03 §4 lists death among its triggers; ISS-305②).
	endDeath = "DEATH"
)

// fightState is the scene's damage and combat state bookkeeping.
type fightState struct {
	damageSeq  uint64 // DamageDealt.event_id
	sessionSeq uint64 // combat_id
	// errs counts settlements the formula library refused (bad panels);
	// they deal no damage.
	errs uint64
	// shots are the projectiles in flight (P1-A14).
	shots []shot
	// zones are the ground zones ticking (P1-A17); zoneSeq numbers them.
	zones   []groundZone
	zoneSeq uint64
	// effectSeq numbers effect instances (creation event, cleanse order).
	effectSeq uint64
	// fx is the effect downlink's bookkeeping (effect_sync.go, P2-S07g).
	fx effectSync
	// behaviorFails counts isolated hook failures; ctxs and depth are the
	// kernel context stack of hook calls.
	behaviorFails uint64
	ctxs          []*kctx
	depth         int
	// trigDepth is the trigger depth of settlements made now: 0 in casts,
	// depth+1 inside the hit hooks of a depth event (05 §8.1); hookBufs
	// are the hooks' instance copies by level.
	trigDepth int
	hookBufs  [][]entity.Effect
	// chain is the trigger chain of the settlements made now (P2-A05);
	// derivedMade counts the derived effects admitted (a hook call that
	// made none is no fire) and derivedDropped those the rate cap dropped.
	chain          chainState
	derivedMade    uint64
	derivedDropped uint64
	// cleaning counts the OnExpire(DEATH / MAP_CHANGE) calls running now:
	// while it is above 0 every settling context call is refused
	// (ISS-271③), in nested hooks too.
	cleaning int
	// modBuf holds the single-hit modifier steps of the settlement being
	// made (rule D6).
	modBuf []api.HitModStep
	// scratch buffers of the status container: stacking, the effect
	// phase's due ticks and the instances an event ended.
	stack  status.Scratch
	due    status.Due
	phase  phaseQueue
	ended  []entity.Effect
	srcBuf []attr.Source
	cands  []hit.Cand
	picks  []hit.Cand
	// areaCands and areaPicks are the ground areas' target buffers
	// (zones.go areaTargets).
	areaCands []hit.Cand
	areaPicks []hit.Cand
	// cleanseBuf holds the cleanse candidates (cleanse.go).
	cleanseBuf []combat.ActiveStatus
	// affixDefs are the synthesised area rows of variant affixes
	// (affix.go), made once per affix and modifier kind.
	affixDefs map[affixDefKey]*cast.EffectDef
}

// SettleErrors is the number of hits the formula library refused.
func (s *Scene) SettleErrors() uint64 { return s.fight.errs }

// InCombat reports whether player e is in combat now (05 §2.2): the
// query recovery, gear changes, line changes and duels use.
func (s *Scene) InCombat(e *entity.Entity) bool {
	return s.cfg.Session != nil && s.cfg.Session.In(&e.Combat.State, s.at)
}

// combatScene is the scene modifier row of a hit: PVP between two
// players, the map's row otherwise.
func (s *Scene) combatScene(a, b *entity.Entity) combat.SceneType {
	switch {
	case a.Kind == entity.Player && b.Kind == entity.Player:
		return combat.ScenePVP
	case s.cfg.CombatScene != "":
		return s.cfg.CombatScene
	}
	return combat.ScenePVE
}

// damaged publishes one settlement: DamageDealt to the target and whoever
// sees it, combat.damage.applied, and the full detail to the debug log.
func (s *Scene) damaged(t zone.Tick, root uint64, marked bool, d *resolve.Detail) {
	s.fight.damageSeq++
	if d.DamageType == "" { // ticks and transfers: the skill's type (05 §8; colours, 04_ux/01)
		d.DamageType = s.damageTypeOf(d.Skill)
	}
	a := &d.Applied
	atk, _ := s.ents.Get(d.Attacker)
	tgt, _ := s.ents.Get(d.Target)
	marked = marked || gmMarked(atk) || gmMarked(tgt)
	if tgt != nil && tgt.Invincible {
		// GM invincibility: the hit settled and is logged in full, the
		// target keeps its HP (P1-D07). The event carries the HP it kept, so
		// a client bar does not dip until the next sync.
		tgt.Combat.HP = d.HPAfter + a.HPDamage
		d.HPAfter = tgt.Combat.HP
		a.Lethal = false
	}
	if tgt != nil { // the hit carries the HP after it: no second message for it
		tgt.Combat.SyncedHP, tgt.Combat.HPSynced = tgt.Combat.HP, true
	}
	s.Emit(t, wsync.Event{Subject: d.Target, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_DamageDealt{DamageDealt: &pb.DamageDealt{
		EventId: s.fight.damageSeq, RootEventId: root, SourceEntityId: uint64(d.Attacker), TargetEntityId: uint64(d.Target),
		SkillId: string(d.Skill), DamageType: d.DamageType, Critical: a.Critical, ShieldAbsorbed: a.Shielded, HpDamage: a.HPDamage,
		TargetHpAfter: d.HPAfter, TargetShieldAfter: d.ShieldAfter, Lethal: a.Lethal, HitWeight: s.hitWeight(d)}}}})
	_ = s.cfg.Telemetry.Emit(telemetry.Event{Name: eventDamage, Class: telemetry.ClassDomain, OccurredUnixMs: int64(t.At),
		ServerTick: t.Seq, TestMarked: marked || s.cfg.TestRange, Fields: []telemetry.Field{
			telemetry.String("formula_version", a.FormulaVersion), telemetry.Int("raw", a.Raw), telemetry.Int("mitigated", a.Mitigated),
			telemetry.Int("shielded", a.Shielded), telemetry.Int("hp_damage", a.HPDamage), telemetry.Bool("critical", a.Critical),
			telemetry.String("skill_id", string(d.Skill)), telemetry.Int("source_entity", int64(d.Attacker)),
			telemetry.Int("target_entity", int64(d.Target)), telemetry.String("map_id", s.cfg.MapID)}})
	s.event(t, api.Event{Name: eventDamage, Subject: api.EntityID(d.Target), Ref: api.SettleRef{Skill: d.Skill}})
	if s.cfg.DamageLog != nil {
		s.cfg.DamageLog(d)
	}
	if s.cfg.CombatLog != nil {
		s.cfg.CombatLog(t, d, marked || s.cfg.TestRange)
	}
	s.channelOnHit(t, atk, tgt, a.HPDamage+a.Shielded)
	s.handoffOnHit(t, atk, tgt, a.HPDamage+a.Shielded)
	s.lootOnHit(t, atk, tgt, a.HPDamage)
	s.tutorialOnHit(atk, tgt, d.Skill)
	s.lethal(d)
}

// engaged records a cast submitted on a hostile target as a combat event
// of its caster (05 §2.2: casting a skill on a hostile target).
func (s *Scene) engaged(t zone.Tick, e *entity.Entity) {
	if e.Cast.Target == 0 {
		return
	}
	if tgt, ok := s.ents.Get(e.Cast.Target); ok {
		s.engage(t, e, tgt)
	}
}

// engage records a qualifying combat event of player e against other and
// announces a new session. Monsters keep no player combat state (their
// leash is the monster rules', P1-A14).
func (s *Scene) engage(t zone.Tick, e, other *entity.Entity) {
	if e.Kind != entity.Player {
		return
	}
	s.cancelHandoff(t, e) // a combat event while handing off cancels it (ISS-273④)
	if s.cfg.Session == nil {
		return
	}
	e.Combat.LastCombat = max(e.Combat.LastCombat, t.At)
	id := s.fight.sessionSeq + 1
	if !s.cfg.Session.Engage(&e.Combat.State, t.At, other.Kind == entity.Player, id) {
		if s.cfg.Session.Due(&e.Combat.State) {
			s.tellCombat(t, e)
		}
		return
	}
	s.fight.sessionSeq = id
	s.emitTelemetryMarked(t, e, false, eventSessionStarted,
		telemetry.Int("combat_id", int64(id)), telemetry.String("scene_type", string(s.combatScene(e, other))))
	s.tellCombat(t, e)
}

// tellCombat sends the player its combat state (P2-S07f): in combat with
// the leave moment, or out of combat (the state already cleared), and
// remembers the moment told for the resend threshold.
func (s *Scene) tellCombat(t zone.Tick, e *entity.Entity) {
	st := &e.Combat.State
	msg := &pb.SelfCombatState{InCombat: st.Active}
	if st.Active {
		msg.LeavesCombatAtUnixMs = int64(st.Until)
		st.Told = st.Until
	}
	s.Emit(t, wsync.Event{Subject: e.ID, Private: true,
		Msg: &pb.WorldEvent{Event: &pb.WorldEvent_SelfCombatState{SelfCombatState: msg}}})
}

// effects is the effect phase: players whose out-of-combat window passed
// leave combat (combat.session.ended).
func (s *Scene) effects(t zone.Tick) {
	s.effectTicks(t)
	if s.cfg.Session == nil {
		return
	}
	for _, e := range s.ents.All() {
		if !e.Combat.State.Active {
			continue
		}
		if end, ok := s.cfg.Session.Expire(&e.Combat.State, t.At); ok {
			s.sessionEnded(t, e, end, endOutOfCombat)
		}
	}
}

// stopCombat ends a dead player's combat session at once (ISS-305②:
// death ends combat, the respawned player starts out of combat): a session
// whose window already passed ends as OUT_OF_COMBAT, any other as DEATH;
// no session, no event.
func (s *Scene) stopCombat(t zone.Tick, e *entity.Entity) {
	if s.cfg.Session == nil || !e.Combat.State.Active {
		return
	}
	if end, ok := s.cfg.Session.Expire(&e.Combat.State, t.At); ok {
		s.sessionEnded(t, e, end, endOutOfCombat)
		return
	}
	if end, ok := s.cfg.Session.Stop(&e.Combat.State, t.At); ok {
		s.sessionEnded(t, e, end, endDeath)
	}
}

// sessionEnded publishes combat.session.ended and ends the statuses that
// last only while in combat.
func (s *Scene) sessionEnded(t zone.Tick, e *entity.Entity, end session.End, reason string) {
	s.emitTelemetryMarked(t, e, false, eventSessionEnded, telemetry.Int("combat_id", int64(end.Session)),
		telemetry.Int("duration_ms", int64(end.Duration)), telemetry.String("end_reason", reason))
	s.tellCombat(t, e)
	s.leftCombat(t, e)
}

// damageTypeOf is the configured damage type of skill, DIRECT for a
// settlement without a skill or a skill without a type (as effectContract).
func (s *Scene) damageTypeOf(skill build.SkillID) string {
	if skill != "" && s.cfg.Skills != nil {
		if en, ok := s.cfg.Skills.Book().Entry(skill); ok && en.Contract.DamageType != "" {
			return en.Contract.DamageType
		}
	}
	return damageTypeDirect
}
