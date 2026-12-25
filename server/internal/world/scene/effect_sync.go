package scene

import (
	"slices"
	"strconv"
	"strings"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Effect downlink (P2-S07g; 02_requirements/05 §7.0.1, 06_data/04 §5.8):
// the sync phase compares each entity's effective statuses (the container's
// Effects without manual passives, and its shields) with what observers
// last heard (entity.EffectMarks) and tells the entity and whoever sees it
// what changed: EffectApplied GAINED for a new instance, STACKS_CHANGED
// for other layers, REFRESHED for a later expiry (or a shield topped up),
// EffectRemoved with a reason for an instance gone. Nothing else is sent
// (总指挥 2026-12-26): a damage-over-time tick, a handler tick or a shield
// absorbing damage changes no mark. Held HIGHEST instances are not in
// effect and not sent; one taking over is a new instance, the one it
// displaced is removed (REPLACED when it went to Held), so the wire set
// never holds one ID twice. The view (entity.EffectView) is rebuilt only
// when a mark changed; the comparison itself allocates nothing.
//
// Removal reasons: the removal paths note theirs (removeWhere, ended:
// api.EndReason mapped by removeReasonOf); otherwise the reason is read
// from the state: held → REPLACED, holder dead → HOLDER_GONE, expired or
// damage over time past its last tick → EXPIRED, a monster walking home
// (its container reset) → SCENE_RULE, a shield → DEPLETED, else DISPELLED.

// effectSync is the downlink's scratch: the removals noted since the last
// pass, the current marks being compared, and the phase thresholds a
// phased boss shows.
type effectSync struct {
	notes    []removalNote
	marks    []entity.EffectMark
	phaseBPS []uint32
	phaseOK  bool
}

// removalNote is a removal with the reason its path gave.
type removalNote struct {
	holder entity.ID
	id     uint64
	reason pb.EffectRemoveReason
}

// removeReasonOf maps an instance's end reason to the wire reason.
func removeReasonOf(r api.EndReason) pb.EffectRemoveReason {
	switch r {
	case api.EndExpire, api.EndMechanicDone:
		return pb.EffectRemoveReason_EFFECT_REMOVE_REASON_EXPIRED
	case api.EndConsumed, api.EndDepleted:
		return pb.EffectRemoveReason_EFFECT_REMOVE_REASON_DEPLETED
	case api.EndDeath, api.EndMapChange:
		return pb.EffectRemoveReason_EFFECT_REMOVE_REASON_HOLDER_GONE
	case api.EndOutOfCombat, api.EndLeaveArea, api.EndSourceLost:
		return pb.EffectRemoveReason_EFFECT_REMOVE_REASON_SCENE_RULE
	}
	return pb.EffectRemoveReason_EFFECT_REMOVE_REASON_DISPELLED // CLEANSE, REMOVED
}

// noteRemoved records why x left holder's container.
func (s *Scene) noteRemoved(holder *entity.Entity, x *entity.Effect, r api.EndReason) {
	if x.Passive {
		return
	}
	s.fight.fx.notes = append(s.fight.fx.notes, removalNote{holder: holder.ID, id: x.InstanceID(), reason: removeReasonOf(r)})
}

// effectSyncAll runs the downlink for every entity (sync phase), then
// forgets the notes it has read.
func (s *Scene) effectSyncAll(t zone.Tick) {
	for _, e := range s.ents.All() {
		s.observedPhases(e)
		s.observedEffects(t, e)
	}
	clear(s.fight.fx.notes)
	s.fight.fx.notes = s.fight.fx.notes[:0]
}

// observedEffects tells e and its observers how e's effective statuses
// changed since they last heard (hot path: no allocation unless a mark
// changed).
func (s *Scene) observedEffects(t zone.Tick, e *entity.Entity) {
	c := &e.Combat
	if len(c.Effects) == 0 && len(c.Shields) == 0 && len(e.EffectMarks) == 0 {
		return
	}
	cur := s.currentMarks(e)
	if slices.Equal(cur, e.EffectMarks) {
		return
	}
	old := e.EffectMarks
	view := s.effectView(e, cur)
	for i := range old {
		if !slices.ContainsFunc(cur, func(m entity.EffectMark) bool { return m.ID == old[i].ID }) {
			s.Emit(t, wsync.Event{Subject: e.ID, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_EffectRemoved{EffectRemoved: &pb.EffectRemoved{
				InstanceId: old[i].ID, TargetEntityId: uint64(e.ID), Reason: s.removeReason(t, e, &old[i])}}}})
		}
	}
	for i := range cur {
		j := slices.IndexFunc(old, func(m entity.EffectMark) bool { return m.ID == cur[i].ID })
		ch := pb.EffectChange_EFFECT_CHANGE_GAINED
		if j >= 0 {
			if ch = changeOf(&old[j], &cur[i]); ch == pb.EffectChange_EFFECT_CHANGE_UNSPECIFIED {
				continue
			}
		}
		s.Emit(t, wsync.Event{Subject: e.ID, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_EffectApplied{
			EffectApplied: s.appliedOf(e, &cur[i], view[i], ch)}}})
	}
	e.EffectMarks, e.EffectView = slices.Clone(cur), view
}

// changeOf is how mark m changed from o (UNSPECIFIED: nothing to tell; a
// shield wearing down is not told).
func changeOf(o, m *entity.EffectMark) pb.EffectChange {
	switch {
	case o.Stacks != m.Stacks:
		return pb.EffectChange_EFFECT_CHANGE_STACKS_CHANGED
	case o.ExpiresAt != m.ExpiresAt || m.Remaining > o.Remaining:
		return pb.EffectChange_EFFECT_CHANGE_REFRESHED
	}
	return pb.EffectChange_EFFECT_CHANGE_UNSPECIFIED
}

// currentMarks fills the scratch marks with e's effective statuses: the
// container's instances (manual passives left out) in container order,
// then its shields, each shield keeping the ID observers know it by (a
// new kind gets the next instance number).
func (s *Scene) currentMarks(e *entity.Entity) []entity.EffectMark {
	cur := s.fight.fx.marks[:0]
	for i := range e.Combat.Effects {
		x := &e.Combat.Effects[i]
		if x.Passive {
			continue
		}
		cur = append(cur, entity.EffectMark{ID: x.InstanceID(), Stacks: max(x.Stacks, 1), ExpiresAt: x.ExpiresAt, Periodic: x.Periodic})
	}
	for i := range e.Combat.Shields {
		sh := &e.Combat.Shields[i]
		j := slices.IndexFunc(e.EffectMarks, func(m entity.EffectMark) bool { return m.Shield == sh.Kind })
		var id uint64
		if j >= 0 {
			id = e.EffectMarks[j].ID
		} else {
			s.fight.effectSeq++
			id = s.fight.effectSeq
		}
		cur = append(cur, entity.EffectMark{ID: id, Shield: sh.Kind, Stacks: 1, ExpiresAt: sh.ExpiresAt, Remaining: sh.Remaining})
	}
	s.fight.fx.marks = cur
	return cur
}

// removeReason is why the instance of mark m left e (see the file comment).
func (s *Scene) removeReason(t zone.Tick, e *entity.Entity, m *entity.EffectMark) pb.EffectRemoveReason {
	for i := range s.fight.fx.notes {
		if n := &s.fight.fx.notes[i]; n.holder == e.ID && n.id == m.ID {
			return n.reason
		}
	}
	switch {
	case m.Shield == "" && slices.ContainsFunc(e.Combat.Held, func(x entity.Effect) bool { return x.InstanceID() == m.ID }):
		return pb.EffectRemoveReason_EFFECT_REMOVE_REASON_REPLACED
	case !e.Alive:
		return pb.EffectRemoveReason_EFFECT_REMOVE_REASON_HOLDER_GONE
	case m.Periodic || m.ExpiresAt > 0 && combat.Expired(m.ExpiresAt, t.At):
		return pb.EffectRemoveReason_EFFECT_REMOVE_REASON_EXPIRED
	case e.Returning():
		return pb.EffectRemoveReason_EFFECT_REMOVE_REASON_SCENE_RULE
	case m.Shield != "":
		return pb.EffectRemoveReason_EFFECT_REMOVE_REASON_DEPLETED
	}
	return pb.EffectRemoveReason_EFFECT_REMOVE_REASON_DISPELLED
}

// effectView builds the wire states of marks cur (same order).
func (s *Scene) effectView(e *entity.Entity, cur []entity.EffectMark) []*pb.EffectState {
	if len(cur) == 0 {
		return nil
	}
	view := make([]*pb.EffectState, 0, len(cur))
	k := 0
	for i := range e.Combat.Effects {
		if x := &e.Combat.Effects[i]; !x.Passive {
			view = append(view, s.instanceState(e, x))
			k++
		}
	}
	for i := range e.Combat.Shields {
		view = append(view, s.shieldState(e, &e.Combat.Shields[i], cur[k+i].ID))
	}
	return view
}

func (s *Scene) instanceState(e *entity.Entity, x *entity.Effect) *pb.EffectState {
	st := &pb.EffectState{InstanceId: x.InstanceID(), TargetEntityId: uint64(e.ID), SourceEntityId: uint64(x.Source),
		StatusId: x.Status, Stacks: uint32(max(x.Stacks, 1)), ExpiresAtUnixMs: int64(x.ExpiresAt)}
	if x.ExpiresAt > 0 {
		st.DurationMs = uint32(max(x.ExpiresAt-x.AppliedAt, 0))
	}
	if d, ok := s.statusDef(x.Status); ok {
		st.Category = categoryOf(d.Category)
	}
	return st
}

// shieldState is a shield as an effect: its effects row (the shield kind)
// gives the status and duration, its ID suffix the source (resolveShield
// names a shield kind#source).
func (s *Scene) shieldState(e *entity.Entity, sh *combat.Shield, id uint64) *pb.EffectState {
	st := &pb.EffectState{InstanceId: id, TargetEntityId: uint64(e.ID), Stacks: 1, ExpiresAtUnixMs: int64(sh.ExpiresAt),
		ShieldRemaining: sh.Remaining, Category: pb.StatusCategory_STATUS_CATEGORY_SHIELD}
	if _, src, ok := strings.Cut(sh.ID, "#"); ok {
		st.SourceEntityId, _ = strconv.ParseUint(src, 10, 64)
	}
	if s.cfg.Skills != nil {
		if d, ok := s.cfg.Skills.Book().Effect(sh.Kind); ok {
			st.StatusId = d.Status
			if sh.ExpiresAt > 0 {
				st.DurationMs = uint32(max(d.Duration, 0))
			}
		}
	}
	return st
}

// categoryOf is the wire value of a status category (UNSPECIFIED for one
// the protocol does not know).
func categoryOf(c combat.StatusCategory) pb.StatusCategory {
	return pb.StatusCategory(pb.StatusCategory_value["STATUS_CATEGORY_"+string(c)])
}

// appliedOf is the EffectApplied of mark m with its wire state st.
func (s *Scene) appliedOf(e *entity.Entity, m *entity.EffectMark, st *pb.EffectState, ch pb.EffectChange) *pb.EffectApplied {
	a := &pb.EffectApplied{Effect: st, Change: ch}
	if m.Shield != "" {
		return a
	}
	if i := slices.IndexFunc(e.Combat.Effects, func(x entity.Effect) bool { return x.InstanceID() == m.ID }); i >= 0 {
		a.RootEventId, a.SourceSkillId = e.Combat.Effects[i].Root, string(e.Combat.Effects[i].Skill)
	}
	return a
}

// observedPhases gives a phased boss its phase thresholds once
// (EntityAppearance.phase_thresholds_bps; the phase itself is the AI's
// Mob.Phase, read when the appearance is built).
func (s *Scene) observedPhases(e *entity.Entity) {
	if e.Kind != entity.Monster || e.Mob.PhaseChecked {
		return
	}
	e.Mob.PhaseChecked = true
	if s.cfg.AI == nil || !s.phased(e) {
		return
	}
	fx := &s.fight.fx
	if !fx.phaseOK {
		fx.phaseOK = true
		for _, b := range s.cfg.AI.Rules().Phases {
			if b > 0 {
				fx.phaseBPS = append(fx.phaseBPS, uint32(b))
			}
		}
	}
	e.Mob.PhaseBPS = fx.phaseBPS
}
