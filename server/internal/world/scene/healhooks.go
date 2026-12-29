package scene

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// The post-heal timing (P2-F03b 合同变更, 总指挥 2026-12-30;
// combat-and-items.md rule D6): after an instant heal of src on tgt
// resolves, OnHealed of src's handler instances that implement
// api.HealWatcher, each let through by its row's trigger (event HEAL, an
// HP condition judged on tgt's HP before the heal, icd_ms) exactly as a
// hit hook. The handler reads a copy of the result; its follow-ups are
// derived settlements (depth+1, the heal's root) through the context. A
// heal area's ticks never get here (zoneHeal calls healAs directly:
// periodic settlements are not root events, 05 §8.1), nor do lifesteal
// and potion ticks.

// healHooks runs the post-heal timing of one settled heal of row effect.
func (s *Scene) healHooks(t zone.Tick, fr *frame, src, tgt *entity.Entity, effect string, r *combat.HealResult) {
	depth := s.fight.trigDepth
	if !s.hooksAt(depth) || !hasHandlers(src) {
		return
	}
	root, skill, marked := s.rootOf(fr)
	var seq uint64
	if fr != nil {
		seq = fr.seqOf(tgt.ID)
	} else {
		seq = s.derivedSeq()
	}
	ev := api.HealEvent{Healer: api.EntityID(src.ID), Target: api.EntityID(tgt.ID), Effect: api.EffectID(effect), Skill: skill,
		Raw: r.Raw, Effective: r.Effective, Overheal: r.Overheal, HP: tgt.Combat.HP, MaxHP: stat(tgt, attr.StatHPMax),
		Root: root, Depth: depth}
	saved, savedChain := s.fight.trigDepth, s.fight.chain
	s.fight.trigDepth = depth + 1
	s.fight.chain = chainState{root: root, base: seq, marked: marked}
	defer func() { s.fight.trigDepth, s.fight.chain = saved, savedChain }()
	s.healWatchers(t, src, tgt, &ev)
}

// healWatchers calls OnHealed of holder's watching instances; a handler
// without the timing is skipped before its trigger is consulted (no fire
// recorded).
func (s *Scene) healWatchers(t zone.Tick, holder, tgt *entity.Entity, ev *api.HealEvent) {
	buf := s.handlerCopies(holder)
	before := ev.HP - ev.Effective
	for i := range buf {
		x := &buf[i]
		h, ok := s.cfg.Behaviors.Effect(api.HandlerID(x.Handler))
		if !ok {
			continue
		}
		w, ok := h.(api.HealWatcher)
		if !ok {
			continue
		}
		d, ok := s.cfg.Skills.Book().Effect(x.Effect)
		if !ok || !s.letThrough(t, holder, tgt, x, d, hookHeal, ev.Root, false, before) {
			continue
		}
		made := s.fight.derivedMade
		s.fight.chain.effect = x.Effect
		ctx := s.acquire(t, holder, nil)
		err := callHealHook(w, ctx, s.apiInstance(holder, x), ev)
		s.release()
		s.fight.chain.effect = ""
		s.settleFire(t, holder, tgt.ID, x, hookName(hookHeal), ev.Root, made, err)
	}
}

func callHealHook(w api.HealWatcher, ctx api.Context, x api.EffectInstance, ev *api.HealEvent) (err error) {
	defer recoverHook(&err)
	return w.OnHealed(ctx, x, *ev)
}
