package scene

import (
	"fmt"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Boss phases (P2-A11; 02_requirements/10 §5): the AI keeps the phase
// (ai.Brain, thresholds MONSTER-MONSTER-TEMPLATES-V1 boss_phase.enter_hp_bps)
// and switches the skill set by ai_tags boss_phase.N; the scene announces
// each phase entered with BossPhaseChanged to whoever sees the monster.
// Only monsters with phased skills announce (the thresholds apply to every
// monster, but only skills tagged for a phase make it a phase). Nothing
// locks HP or pauses the fight; the presentation is the client's.

// phaseIDPrefix is the ai_tags prefix naming a phase (cast.Book reads the
// same tag); BossPhaseChanged.phase_id is the configured tag.
const phaseIDPrefix = "boss_phase."

// PhaseEntered implements ai.Host.
func (s *Scene) PhaseEntered(e *entity.Entity, phase, count uint8, threshold num.BPS) {
	if !s.phased(e) {
		return
	}
	t := zone.Tick{Seq: s.tick, At: s.at}
	s.Emit(t, wsync.Event{Subject: e.ID, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_BossPhaseChanged{
		BossPhaseChanged: &pb.BossPhaseChanged{EntityId: uint64(e.ID), PhaseIndex: uint32(phase),
			PhaseId: fmt.Sprintf("%s%d", phaseIDPrefix, phase), PhaseCount: uint32(count),
			HpThresholdBps: uint32(max(threshold, 0))}}}})
}

// phased reports a monster with a skill tagged for a boss phase.
func (s *Scene) phased(e *entity.Entity) bool {
	if s.cfg.Skills == nil {
		return false
	}
	for _, id := range e.Mob.Skills {
		if en, ok := s.cfg.Skills.Book().Entry(id); ok && en.AI.Phase != 0 {
			return true
		}
	}
	return false
}
