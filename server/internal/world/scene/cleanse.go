package scene

import (
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Normal cleanse (P2-A04; 02_requirements/05 §7.0.1 末段, 04 §7.2 回春术):
// an effects row with handler_id normal_cleanse (cast.HandlerNormalCleanse,
// bcd_a2_cleanse) removes flat_value statuses from its target, one at a
// time, each chosen by rules/combat Cleanse: statuses whose dictionary row
// is not NORMAL_CLEANSE are filtered out (hard control, root, knockback,
// super armour, school resources, instance mechanics, shields and buffs),
// then the longest remaining time (latest expiry), then the smallest
// creation event ID. Only effective instances are candidates; a HIGHEST
// source held behind the removed one takes over (held.go). Nothing left to
// cleanse ends it quietly. Like a HEAL row, the generic behaviour does not
// apply it from a cast: a module picks the ally and calls
// Context.ApplyEffect.

// cleanse applies cleanse row d to tgt.
func (s *Scene) cleanse(t zone.Tick, tgt *entity.Entity, d *cast.EffectDef) error {
	if d.Flat < 1 {
		return fmt.Errorf("scene: cleanse %s removes %d statuses", d.ID, d.Flat)
	}
	p := s.statusParams()
	for range d.Flat {
		cur := s.fight.cleanseBuf[:0]
		for i := range tgt.Combat.Effects {
			x := &tgt.Combat.Effects[i]
			if _, ok := s.statusDef(x.Status); ok {
				cur = append(cur, combat.ActiveStatus{StatusID: x.Status, Effect: x.Effect, ExpiresAt: x.ExpiresAt,
					CreatedEvent: x.Created, Stacks: max(x.Stacks, 1), Value: x.Value})
			}
		}
		s.fight.cleanseBuf = cur
		_, gone, err := combat.Cleanse(p, cur)
		if errors.Is(err, combat.ErrNothingToCleanse) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("scene: cleanse %s on %d: %w", d.ID, tgt.ID, err)
		}
		s.removeWhere(t, tgt, func(x *entity.Effect) bool {
			return x.Created == gone.CreatedEvent && x.Status == gone.StatusID
		}, api.EndCleanse)
	}
	return nil
}
