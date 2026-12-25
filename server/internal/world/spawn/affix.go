package spawn

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/world/affix"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// drawAffix gives a rare monster its variant affix (10 §6): one draw from
// the legal pool of its rank and node on the spawn's RNG_GEN stream. An
// open-world rare is never a boss and never near a cave extraction point.
// A rank with no draw, or an empty pool, gets none.
func (s *Spawner) drawAffix(p *pool, t Template, r *rng.Source, e *entity.Entity) error {
	if s.cfg.Affixes == nil || t.Rank != rankRare {
		return nil
	}
	a, legal, ok := s.cfg.Affixes.Draw(affix.Subject{Rank: t.Rank, Node: t.Node}, r, p.legal)
	p.legal = legal
	if !ok {
		return nil
	}
	return Affixed(e, a)
}

// Affixed puts affix a on monster e: the affix itself (the scene registers
// its triggers from its modifiers), its attribute provider (rule D3 way
// 1; the panel is recomputed from all providers) and, for an
// ATTACK_INTERVAL_RATIO modifier, the basic attack interval scaled from
// the rank interval the monster was built with.
func Affixed(e *entity.Entity, a *affix.Affix) error {
	if m, ok := a.Mod(affix.AttackInterval); ok {
		iv, err := combat.ScaledInterval(e.Combat.Interval, m.ValueBPS)
		if err != nil {
			return fmt.Errorf("spawn: affix %s: %w", a.ID, err)
		}
		e.Combat.Interval = iv
	}
	e.Mob.Affix = a
	e.Attrs.Put(affix.Provider{A: a})
	return nil
}
