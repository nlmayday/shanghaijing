package scene

import (
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// wantPassives are the manual node effects living player e should carry:
// manuals.passive_nodes of its effective manual up to its realm (P1-A17
// follow-up ①), those whose handler_id is registered. Nodes without a
// registered handler are mechanics the configuration check reports.
func (s *Scene) wantPassives(e *entity.Entity) []string {
	if s.cfg.Skills == nil || s.cfg.Behaviors == nil || e.Kind != entity.Player || !e.Alive {
		return nil
	}
	return s.cfg.Skills.Book().Passives(s.cfg.Skills.Manual(e), e.Skills.Node)
}

// passiveOK reports whether node effect id is one the kernel puts on a
// player: a registered handler.
func (s *Scene) passiveOK(id string) bool {
	d, ok := s.cfg.Skills.Book().Effect(id)
	return ok && s.handlerOf(d) != nil
}

// syncPassives makes e's passive instances match its manual and realm:
// instances no longer granted end (OnExpire REMOVED), missing ones are
// put on as permanent handler instances without status (the status a node
// names is what its handler applies to others) and get OnApply. Called
// when the loadout, manual or node changes and on respawn; death empties
// the container with everything else.
func (s *Scene) syncPassives(t zone.Tick, e *entity.Entity) {
	want := s.wantPassives(e)
	var ended []entity.Effect
	kept := e.Combat.Effects[:0]
	for _, x := range e.Combat.Effects {
		if x.Passive && !slices.Contains(want, x.Effect) {
			ended = append(ended, x)
			continue
		}
		kept = append(kept, x)
	}
	clear(e.Combat.Effects[len(kept):])
	e.Combat.Effects = kept
	var added []entity.Effect
	for _, id := range want {
		if !s.passiveOK(id) || slices.ContainsFunc(e.Combat.Effects, func(x entity.Effect) bool { return x.Passive && x.Effect == id }) {
			continue
		}
		d, _ := s.cfg.Skills.Book().Effect(id)
		s.fight.effectSeq++
		x := entity.Effect{Effect: id, Handler: d.Handler, Source: e.ID, Stacks: 1, AppliedAt: t.At, Created: s.fight.effectSeq,
			Interval: d.Interval, Passive: true}
		e.Combat.Effects = append(e.Combat.Effects, x)
		added = append(added, x)
	}
	if len(ended) > 0 || len(added) > 0 {
		s.effectsChanged(e)
	}
	for i := range ended {
		s.handlerEnd(t, e, &ended[i], api.EndRemoved)
	}
	for i := range added {
		d, _ := s.cfg.Skills.Book().Effect(added[i].Effect)
		h := s.handlerOf(d)
		ctx := s.acquire(t, e, nil)
		err := callApply(h, ctx, s.apiInstance(e, &added[i]))
		s.release()
		if err != nil {
			s.failed("OnApply", added[i].Handler, e.ID, err)
		}
	}
}
