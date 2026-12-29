package scene

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
	"github.com/nlmayday/shanghaijing/server/internal/world/ai"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// Threat (02_requirements/10 §4, P2-A06): H = 有效生命伤害 + 0.5×有效治疗 +
// 0.25×有效承伤 + 技能固定仇恨. The scene hands each source to the AI;
// the amounts are rules/combat's and the weights configuration's.

// threat hands one settled damage to the AI: a player's effective HP
// damage on a monster, times the hit threat factor of its skill's class
// (镇岳 ×3); a monster's effective HP damage on a player, as damage taken
// by that player on the monster's table.
func (s *Scene) threat(attacker, target *entity.Entity, hpDamage int64, factor num.RatioFP) {
	if s.cfg.AI == nil {
		return
	}
	switch {
	case target.Kind == entity.Monster:
		s.cfg.AI.HitBy(s, target, attacker, hpDamage, factor, s.at)
	case attacker.Kind == entity.Monster && target.Kind == entity.Player:
		s.cfg.AI.Taken(s, attacker, target, hpDamage, s.at)
	}
}

// hitThreatFactor is the hit threat factor of skill row c's class
// (classes.skill_hit_threat_factor_fp): 1 for monsters and without a book.
func (s *Scene) hitThreatFactor(c *skill.Contract) num.RatioFP {
	if s.cfg.Skills == nil || c.Owner == "" {
		return num.RatioOne
	}
	return s.cfg.Skills.Book().HitThreatFactor(c.Owner)
}

// healThreat hands an effective heal to the AI.
func (s *Scene) healThreat(healer, target *entity.Entity, effective int64) {
	if s.cfg.AI != nil {
		s.cfg.AI.Healed(s, healer, target, effective, s.at)
	}
}

// addThreat adds flat threat points of source on a monster holder
// (Context.AddThreat): no factor, no first hit, no boss phase.
func (s *Scene) addThreat(source, holder *entity.Entity, amount int64) {
	if s.cfg.AI != nil && holder.Kind == entity.Monster {
		s.cfg.AI.Add(s, holder, source, amount, s.at)
	}
}

// AddFixedThreat implements api.Context: the fixed threat of effects row
// from (its coefficient_fp of holder's current highest threat; 镇岳击 20%,
// 04 §6.1) for source on monster holder, not multiplied by the class hit
// factor. It returns the threat added in ThreatScale units (0 on a
// non-monster holder or a monster that takes no threat now).
func (c *kctx) AddFixedThreat(holder, source api.EntityID, from api.EffectID) (int64, error) {
	if err := c.settling(); err != nil {
		return 0, err
	}
	h, err := c.living(holder)
	if err != nil {
		return 0, err
	}
	src, err := c.living(source)
	if err != nil {
		return 0, err
	}
	d, ok := c.s.cfg.Skills.Book().Effect(string(from))
	if !ok {
		return 0, fmt.Errorf("%w: effect %s", errNoRow, from)
	}
	if c.s.cfg.AI == nil || h.Kind != entity.Monster {
		return 0, nil
	}
	return c.s.cfg.AI.AddFixed(c.s, h, src, d.Coef, c.t.At), nil
}

// Threat implements api.Context: source's threat on monster holder in
// ThreatScale units (0 off its table or for a non-monster).
func (c *kctx) Threat(holder, source api.EntityID) int64 {
	h, ok := c.ent(holder)
	if !ok || h.Kind != entity.Monster {
		return 0
	}
	return ai.Threat(h, entity.ID(source))
}
