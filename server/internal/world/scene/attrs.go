package scene

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/world/attrs"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// AttrCalls is the number of attribute aggregations so far (P1-A08: none
// while no entity's sources change).
func (s *Scene) AttrCalls() uint64 {
	if s.attrs == nil {
		return 0
	}
	return s.attrs.Calls()
}

// AttrErrors counts failed recomputations; the entity keeps its previous
// panel and stays stale, so the next tick retries.
func (s *Scene) AttrErrors() uint64 { return s.attrErrs }

// refresh recomputes the panels whose sources changed, once per tick
// before movement, and tells each player which of its stats changed.
func (s *Scene) refresh(t zone.Tick) {
	if s.attrs == nil {
		return
	}
	for _, e := range s.ents.All() {
		if !e.Attrs.Dirty() {
			if e.DetailDue {
				s.sendDetail(t, e, e.DetailReq)
			}
			continue
		}
		_ = s.recomputePanel(t, e, true)
	}
}

// recomputePanel recomputes e's stale panel as a whole (rule A1) and tells
// a player what changed: AttributesSync, SkillDamageSync when skills, and
// the AttributeDetailView split by the same aggregation when its window is
// subscribed (attrdetail.go). A failure is counted; the panel stays stale.
func (s *Scene) recomputePanel(t zone.Tick, e *entity.Entity, skills bool) error {
	old := e.Stats.Values
	sub := e.Kind == entity.Player && e.Skills.AttrDetail
	var d attrs.Detail
	var err error
	if sub {
		_, err = s.attrs.RefreshDetail(e, &d)
	} else {
		_, err = s.attrs.Refresh(e)
	}
	if err != nil {
		s.attrErrs++
		return err
	}
	if e.Kind != entity.Player {
		return nil
	}
	s.attrSync(t, e, &old)
	if skills {
		s.skillDamageSync(t, e)
	}
	if sub {
		s.sendView(t, e, e.DetailReq, d)
	}
	return nil
}

// skillDamageSync tells the player, after the tick's AttributesSync, the
// skills whose forecast damage range the new panel changed (SkillDamageSync,
// same panel version), and keeps its skill view current so the snapshot and
// the next SelfSkillsChanged carry the same ranges.
func (s *Scene) skillDamageSync(t zone.Tick, e *entity.Entity) {
	if s.cfg.Skills == nil || e.SkillView == nil {
		return
	}
	ranges, next := s.cfg.Skills.DamageSync(e, e.SkillView)
	if len(ranges) == 0 {
		return
	}
	e.SkillView = next
	msg := &pb.SkillDamageSync{Ranges: ranges, PanelVersion: e.Stats.PanelVersion}
	s.Emit(t, wsync.Event{Subject: e.ID, Private: true,
		Msg: &pb.WorldEvent{Event: &pb.WorldEvent_SkillDamageSync{SkillDamageSync: msg}}})
}

// attrSync emits AttributesSync with the changed stats to the player only.
func (s *Scene) attrSync(t zone.Tick, e *entity.Entity, old *[attr.NumStats]int64) {
	msg := &pb.AttributesSync{PanelVersion: e.Stats.PanelVersion, EffectiveMoveSpeedMmS: e.Speed()}
	for i, id := range attr.AllStats() {
		if v := e.Stats.Values[i]; v != old[i] {
			msg.Stats = append(msg.Stats, &pb.StatEntry{StatId: string(id), Value: v})
		}
	}
	s.Emit(t, wsync.Event{Subject: e.ID, Private: true,
		Msg: &pb.WorldEvent{Event: &pb.WorldEvent_AttributesSync{AttributesSync: msg}}})
}

// regen restores mana by MP_REGEN for the time since the previous tick
// (02_requirements/05 §2.1, regen_in_combat true), living entities only.
// It runs when a tick begins, before its commands, as the timeline
// kernel restores before its casts (P1-A09 runtime and kernel agree).
// Players out of combat also regenerate HP here (regenHP, DEC-2026-169).
func (s *Scene) regen(t zone.Tick) {
	elapsed := t.At - s.regenAt
	if !s.regenSeen {
		elapsed = 0
	}
	s.regenAt, s.regenSeen = t.At, true
	if elapsed <= 0 {
		return
	}
	mpMax, _ := attr.StatMPMax.Index()
	rate, _ := attr.StatMPRegen.Index()
	hpMax, _ := attr.StatHPMax.Index()
	for _, e := range s.ents.All() {
		s.regenHP(e, elapsed, e.Stats.Values[hpMax])
		if !e.Alive {
			continue
		}
		c := &e.Combat
		c.MP, c.MPCarry = attr.RegenMP(c.MP, e.Stats.Values[mpMax], e.Stats.Values[rate], elapsed, c.MPCarry)
	}
}
