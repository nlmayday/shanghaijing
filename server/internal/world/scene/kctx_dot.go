package scene

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Context capability added for P2-F03 (丹修; combat-and-items.md 合同变更
// 2026-12-30): settling a damage over time early.

// SettleDot settles the remaining ticks of every instance of row spec.Dot
// that Self put on spec.Target now, one hit each, and removes them; other
// sources' instances are not touched.
func (c *kctx) SettleDot(spec api.DotSettleSpec) (int, error) {
	if err := c.settling(); err != nil {
		return 0, err
	}
	tgt, err := c.living(spec.Target)
	if err != nil {
		return 0, err
	}
	book := c.s.cfg.Skills.Book()
	dot, ok := book.Effect(string(spec.Dot))
	if !ok || dot.Kind != kindDamage || dot.Interval <= 0 {
		return 0, fmt.Errorf("%w: damage over time effect %q", errNoRow, spec.Dot)
	}
	ratio, ok := book.Effect(string(spec.Ratio))
	if !ok {
		return 0, fmt.Errorf("%w: settle ratio effect %q", errNoRow, spec.Ratio)
	}
	if err := c.s.derivedOK(c.t, c.self); err != nil {
		return 0, err
	}
	_, _, marked := c.s.rootOf(c.fr)
	return c.s.settleDots(c.t, c.self.ID, tgt, dot, ratio.Coef, marked)
}

// settleDots settles and removes the instances of DoT row d that src put
// on tgt, in container order (hot path: no allocation).
func (s *Scene) settleDots(t zone.Tick, src entity.ID, tgt *entity.Entity, d *cast.EffectDef, ratio num.RatioFP, marked bool) (int, error) {
	n := 0
	for i := 0; i < len(tgt.Combat.Effects); {
		x := tgt.Combat.Effects[i]
		if x.Effect != d.ID || !x.Periodic || x.Source != src {
			i++
			continue
		}
		if !tgt.Alive || x.Dot.TotalTicks() <= x.Ticked {
			i++ // nothing left to settle: its last tick ends it
			continue
		}
		s.dropInstance(t, tgt, i, &x)
		if err := s.settleEarly(t, tgt, &x, ratio, marked); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// dropInstance removes tgt's instance at i (x, its copy) as consumed.
func (s *Scene) dropInstance(t zone.Tick, tgt *entity.Entity, i int, x *entity.Effect) {
	fx := tgt.Combat.Effects
	copy(fx[i:], fx[i+1:])
	fx[len(fx)-1] = entity.Effect{}
	tgt.Combat.Effects = fx[:len(fx)-1]
	s.noteRemoved(tgt, x, api.EndConsumed)
	s.effectsChanged(tgt)
	s.emitPromoted(t, tgt)
}

// settleEarly lands the one hit settling x's remaining ticks at ratio
// (rules/combat SettleRemaining) through the tick pipeline: x's locked
// snapshot and layers, credited to x's source, under x's root as a
// non-root event (no hit hooks), on a hit sequence after its last tick.
func (s *Scene) settleEarly(t zone.Tick, tgt *entity.Entity, x *entity.Effect, ratio num.RatioFP, marked bool) error {
	if s.cfg.Resolver == nil || tgt.Returning() {
		return nil
	}
	dot, left, err := combat.SettleRemaining(x.Dot, x.Ticked, ratio)
	if err != nil {
		return fmt.Errorf("scene: settle %s on %d: %w", x.Effect, tgt.ID, err)
	}
	src := tgt
	if a, ok := s.ents.Get(x.Source); ok {
		src = a
	}
	share, guard := s.sharing(t, tgt)
	det, err := s.cfg.Resolver.Tick(resolve.TickInput{EventID: x.Root, HitSeq: x.Seq<<dotSeqBase + uint64(x.Dot.TotalTicks()) + 1,
		Dot: &dot, Attacker: x.Source, Skill: x.Skill, Target: tgt, Scene: s.combatScene(src, tgt), TransferBPS: share})
	if err != nil {
		return fmt.Errorf("scene: settle %s on %d: %w", x.Effect, tgt.ID, err)
	}
	det.Effect, det.Early = x.Effect, resolve.Early{Remaining: left, Ratio: ratio}
	s.damaged(t, x.Root, marked, &det)
	s.shareOut(t, src, guard, &det, x.Skill, marked)
	s.threat(src, tgt, det.Applied.HPDamage, num.RatioOne)
	return nil
}
