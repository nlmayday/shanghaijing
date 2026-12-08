package scene

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// HealForTest settles effects row effect as a heal from src on tgt, as an
// area heal when area is set (the caster's skill shape decides it in a
// cast).
func (s *Scene) HealForTest(t zone.Tick, src, tgt *entity.Entity, effect string, area bool) (combat.HealResult, error) {
	s.begin(t)
	d, _ := s.cfg.Skills.Book().Effect(effect)
	return s.heal(t, nil, src, tgt, d, area)
}
