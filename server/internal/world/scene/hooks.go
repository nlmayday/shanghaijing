package scene

import (
	"errors"
	"slices"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// fireRetention is how long a trigger fire is remembered for the
// once-per-effect-target-root rule when the row's ICD is shorter (longer
// than any windup plus projectile flight; engineering constant).
const fireRetention num.Millis = 10_000

// errRateCap: a derived settlement over the character's trigger rate cap
// (05 §8.1: dropped, not queued).
var errRateCap = errors.New("scene: derived settlement over the trigger rate cap")

// hookKind is a hit hook timing.
type hookKind uint8

const (
	hookTakeHit hookKind = iota + 1
	hookHit
	hookKill
)

// hitHooks runs the effect handler timings of one settled direct hit of
// atk on tgt (P1-A17 follow-up ②): OnTakeHit of tgt's handler instances,
// then OnHit of atk's, then, when the hit was lethal, OnKill of atk's;
// each holder's instances in container order. Events at depth ≥
// trigger.max_depth call nothing (05 §8.1); a row's trigger lets through
// only its event, its TARGET_HAS_<S> condition and its icd_ms, once per
// target and root. Settlements made inside the hooks are derived: depth+1.
func (s *Scene) hitHooks(t zone.Tick, atk, tgt *entity.Entity, d *resolve.Detail, ref api.SettleRef, root uint64, depth int) {
	if !s.hooksAt(depth) {
		return
	}
	ev := api.HitEvent{Attacker: api.EntityID(atk.ID), Target: api.EntityID(tgt.ID), Ref: ref, Critical: d.Applied.Critical,
		HPDamage: d.Applied.HPDamage, Lethal: d.Applied.Lethal, Root: root, Depth: depth}
	saved := s.fight.trigDepth
	s.fight.trigDepth = depth + 1
	defer func() { s.fight.trigDepth = saved }()
	s.holderHooks(t, tgt, atk, hookTakeHit, &ev)
	s.holderHooks(t, atk, tgt, hookHit, &ev)
	if ev.Lethal {
		s.holderHooks(t, atk, tgt, hookKill, &ev)
	}
}

// hooksAt reports whether an event at depth calls hooks: there are
// modules and depth is below trigger.max_depth.
func (s *Scene) hooksAt(depth int) bool {
	return s.cfg.Behaviors != nil && s.cfg.Skills != nil && depth < s.cfg.Skills.Book().Combat().Triggers.MaxDepth
}

// hasHandlers reports whether e holds a handler instance.
func hasHandlers(e *entity.Entity) bool {
	for i := range e.Combat.Effects {
		if e.Combat.Effects[i].Handler != "" {
			return true
		}
	}
	return false
}

// holderHooks calls one timing on holder's handler instances; other is
// the other party of the hit. The instances are copied first: a hook may
// change the container.
func (s *Scene) holderHooks(t zone.Tick, holder, other *entity.Entity, k hookKind, ev *api.HitEvent) {
	lvl := s.fight.trigDepth
	for len(s.fight.hookBufs) < lvl {
		s.fight.hookBufs = append(s.fight.hookBufs, nil)
	}
	buf := s.fight.hookBufs[lvl-1][:0]
	for i := range holder.Combat.Effects {
		if holder.Combat.Effects[i].Handler != "" {
			buf = append(buf, holder.Combat.Effects[i])
		}
	}
	s.fight.hookBufs[lvl-1] = buf
	for i := range buf {
		x := &buf[i]
		d, ok := s.cfg.Skills.Book().Effect(x.Effect)
		if !ok || !s.letThrough(t, holder, other, x, d, k, ev) {
			continue
		}
		h, ok := s.cfg.Behaviors.Effect(api.HandlerID(x.Handler))
		if !ok {
			continue
		}
		ctx := s.acquire(t, holder, nil)
		err := callHitHook(h, ctx, s.apiInstance(holder, x), k, ev)
		s.release()
		if errors.Is(err, api.ErrNotFired) {
			unfire(holder, x.Effect, other.ID, ev.Root, t.At)
			continue
		}
		if err != nil {
			s.failed(hookName(k), x.Handler, holder.ID, err)
		}
	}
}

// unfire forgets the fire letThrough just recorded for a hook that
// returned api.ErrNotFired: its own condition did not hold, so the row's
// ICD and the once per target and root rule stay as they were (P2-F04).
func unfire(holder *entity.Entity, effect string, target entity.ID, root uint64, at num.Millis) {
	fires := holder.Combat.Fires
	for i := len(fires) - 1; i >= 0; i-- {
		f := fires[i]
		if f.Effect == effect && f.Target == target && f.Root == root && f.At == at {
			holder.Combat.Fires = slices.Delete(slices.Clone(fires), i, i+1)
			return
		}
	}
}

func hookName(k hookKind) string {
	switch k {
	case hookTakeHit:
		return "OnTakeHit"
	case hookKill:
		return "OnKill"
	}
	return "OnHit"
}

func callHitHook(h api.EffectHandler, ctx api.Context, x api.EffectInstance, k hookKind, ev *api.HitEvent) (err error) {
	defer recoverHook(&err)
	switch k {
	case hookTakeHit:
		return h.OnTakeHit(ctx, x, *ev)
	case hookKill:
		return h.OnKill(ctx, x, api.KillEvent{Killer: ev.Attacker, Victim: ev.Target, Ref: ev.Ref})
	}
	return h.OnHit(ctx, x, *ev)
}

// letThrough applies a row's trigger before its hook (rule D3 way 2): a
// row without trigger event gets every timing; with one, only the
// matching timing (CRIT: a critical hit's OnHit), only when the other
// party carries the condition's status, at most once per target and root
// event and not within icd_ms of the last call. A call let through is
// recorded on the holder.
func (s *Scene) letThrough(t zone.Tick, holder, other *entity.Entity, x *entity.Effect, d *cast.EffectDef, k hookKind, ev *api.HitEvent) bool {
	tr := d.Trigger
	if tr.Event == "" {
		return true
	}
	switch {
	case k == hookTakeHit && tr.Event == combat.TriggerOnTakeHit:
	case k == hookKill && tr.Event == combat.TriggerOnKill:
	case k == hookHit && (tr.Event == combat.TriggerOnHit || tr.Event == combat.TriggerOnCrit && ev.Critical):
	default:
		return false
	}
	if st := conditionStatusOf(tr.Condition); st != "" && other.StacksOf(st, 0) == 0 {
		return false
	}
	fires := holder.Combat.Fires[:0]
	ok := true
	for _, f := range holder.Combat.Fires {
		if t.At-f.At >= s.retention(f.Effect) {
			continue // forgotten (the slice is reused in place)
		}
		fires = append(fires, f)
		if f.Effect != x.Effect {
			continue
		}
		if (ev.Root != 0 && f.Root == ev.Root && f.Target == other.ID) || (tr.ICD > 0 && t.At < f.At+tr.ICD) {
			ok = false
		}
	}
	if ok {
		fires = append(fires, entity.TriggerFire{Effect: x.Effect, Target: other.ID, Root: ev.Root, At: t.At})
	}
	holder.Combat.Fires = fires
	return ok
}

// retention is how long a fire of effect id is remembered: its ICD, at
// least fireRetention.
func (s *Scene) retention(id string) num.Millis {
	if d, ok := s.cfg.Skills.Book().Effect(id); ok {
		return max(fireRetention, d.Trigger.ICD)
	}
	return fireRetention
}

// conditionStatusOf is the status a trigger condition tests on the other
// party: TARGET_HAS_<S> and TARGET_IN_<S> test status <s> (lower case,
// the status dictionary's IDs); other codes are left to the handler.
func conditionStatusOf(cond string) string {
	for _, p := range []string{conditionTargetHas, "TARGET_"} {
		if rest, ok := strings.CutPrefix(cond, p); ok && rest != "" {
			return strings.ToLower(rest)
		}
	}
	return ""
}

// derivedOK admits one derived settlement of e (made inside a hit hook)
// under trigger.rate_per_second (05 §8.1); settlements at depth 0 always
// pass.
func (s *Scene) derivedOK(t zone.Tick, e *entity.Entity) error {
	if s.fight.trigDepth == 0 || s.cfg.Skills == nil {
		return nil
	}
	p := s.cfg.Skills.Book().Combat().Triggers
	kept := e.Combat.Derived[:0]
	for _, at := range e.Combat.Derived {
		if t.At-at < p.RateWindow {
			kept = append(kept, at)
		}
	}
	e.Combat.Derived = kept
	if len(kept) >= p.RatePerWindow {
		return errRateCap
	}
	e.Combat.Derived = append(e.Combat.Derived, t.At)
	return nil
}
