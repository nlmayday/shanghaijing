package scene

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// fireRetention is how long a trigger fire is remembered for the
// once-per-effect-target-root rule when the row's interval is shorter
// (longer than any windup plus projectile flight; engineering constant).
const fireRetention num.Millis = 10_000

// derivedSeqBase starts the hit sequences of settlements made without a
// cast frame under a root (hit hooks, ticking effects): derivedSeqBase |
// base<<8 | n, base the sequence they hang off (P2-A05: their RNG_COMBAT
// draws are their own, never another hit's).
const derivedSeqBase uint64 = 1 << 62

// errRateCap: a derived settlement over the character's trigger rate cap
// (05 §8.1: dropped, not queued).
var errRateCap = errors.New("scene: derived settlement over the trigger rate cap")

// chainState is the trigger chain the settlements made now belong to
// (05 §8.1, P2-A05). root, marked and base give settlements without a
// cast frame their root event, test mark and hit sequences (extra numbers
// them); nonRoot marks settlements that are not root events (a ticking
// effect's, an expiring one's): they call no hit hooks; effect is the
// trigger source whose hook runs (drop logs).
type chainState struct {
	root, base, extra uint64
	marked, nonRoot   bool
	effect            string
}

// derivedSeq is the hit sequence of the next settlement made without a
// cast frame: 0 outside any chain (a GM or item application, as before).
func (s *Scene) derivedSeq() uint64 {
	c := &s.fight.chain
	if c.root == 0 {
		return 0
	}
	c.extra++
	return derivedSeqBase | c.base<<8 | c.extra
}

// hookKind is a hit hook timing.
type hookKind uint8

const (
	hookTakeHit hookKind = iota + 1
	hookHit
	hookKill
	hookHeal // the post-heal timing (P2-F03b)
)

// hitHooks runs the effect handler timings of one settled direct hit of
// atk on tgt (P1-A17 follow-up ②): OnTakeHit of tgt's handler instances,
// then OnHit of atk's, then, when the hit was lethal, OnKill of atk's;
// each holder's instances in container order. Events at depth ≥
// trigger.max_depth call nothing (05 §8.1); each instance is a registered
// trigger source (cast.TriggerSource) let through by letThrough.
// Settlements made inside the hooks are derived: depth+1, root and test
// mark of the hit, hit sequences hanging off seq.
func (s *Scene) hitHooks(t zone.Tick, atk, tgt *entity.Entity, d *resolve.Detail, ref api.SettleRef, root, seq uint64, marked bool, depth int) {
	if !s.hooksAt(depth) {
		return
	}
	a := &d.Applied
	ev := api.HitEvent{Attacker: api.EntityID(atk.ID), Target: api.EntityID(tgt.ID), Ref: ref, Critical: a.Critical, Blocked: a.Blocked,
		Final: d.Hit.Final, HPDamage: a.HPDamage, Shielded: a.Shielded, Transferred: a.Transferred, Lethal: a.Lethal, Root: root, Depth: depth}
	saved, savedChain := s.fight.trigDepth, s.fight.chain
	s.fight.trigDepth = depth + 1
	s.fight.chain = chainState{root: root, base: seq, marked: marked}
	defer func() { s.fight.trigDepth, s.fight.chain = saved, savedChain }()
	s.holderHooks(t, tgt, atk, hookTakeHit, &ev)
	s.holderHooks(t, atk, tgt, hookHit, &ev)
	if ev.Lethal {
		s.holderHooks(t, atk, tgt, hookKill, &ev)
	}
}

// hooksAt reports whether an event at depth calls hooks: there are
// modules, depth is below trigger.max_depth and the settlement is a root
// event or derived from one (a ticking effect's is neither).
func (s *Scene) hooksAt(depth int) bool {
	return s.cfg.Behaviors != nil && s.cfg.Skills != nil && !s.fight.chain.nonRoot &&
		depth < s.cfg.Skills.Book().Combat().Triggers.MaxDepth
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
	buf := s.handlerCopies(holder)
	for i := range buf {
		x := &buf[i]
		d, ok := s.cfg.Skills.Book().Effect(x.Effect)
		if !ok || !s.letThrough(t, holder, other, x, d, k, ev.Root, ev.Critical, other.Combat.HP) {
			continue
		}
		h, ok := s.cfg.Behaviors.Effect(api.HandlerID(x.Handler))
		if !ok {
			unfire(holder, x.Effect, other.ID, ev.Root, t.At)
			continue
		}
		s.callHook(t, holder, other, h, x, k, ev)
	}
}

// handlerCopies copies holder's handler instances into the hook buffer of
// the current trigger depth (reused: the hot path does not allocate) and
// returns it: a hook may change the container.
func (s *Scene) handlerCopies(holder *entity.Entity) []entity.Effect {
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
	return buf
}

// callHook runs one let-through hook. The call is a fire of its trigger
// source only when it made a derived effect (05 §8.1: a derived trigger is
// the extra effect a hit brings about; a hook that only counts, or whose
// own condition did not hold, api.ErrNotFired, or whose effect the rate
// cap dropped, fired nothing): otherwise the fire letThrough recorded is
// forgotten, so the interval and the once per target and root rule stay
// as they were (P2-F04, P2-A05).
func (s *Scene) callHook(t zone.Tick, holder, other *entity.Entity, h api.EffectHandler, x *entity.Effect, k hookKind, ev *api.HitEvent) {
	made := s.fight.derivedMade
	s.fight.chain.effect = x.Effect
	ctx := s.acquire(t, holder, nil)
	err := callHitHook(h, ctx, s.apiInstance(holder, x), k, ev)
	s.release()
	s.fight.chain.effect = ""
	s.settleFire(t, holder, other.ID, x, hookName(k), ev.Root, made, err)
}

// settleFire closes one hook call made when derivedMade was made: the
// call is a fire only when it made a derived effect, otherwise the fire
// letThrough recorded is forgotten; a failure is logged (a rate-cap drop
// is logged where it happens).
func (s *Scene) settleFire(t zone.Tick, holder *entity.Entity, other entity.ID, x *entity.Effect, name string, root uint64, made uint64,
	err error) {
	if errors.Is(err, api.ErrNotFired) || (err == nil && s.fight.derivedMade == made) {
		unfire(holder, x.Effect, other, root, t.At)
		return
	}
	if err != nil && !errors.Is(err, errRateCap) {
		s.failed(name, x.Handler, holder.ID, err)
	}
}

// unfire forgets the fire letThrough recorded for effect on target under
// root at at (in place: the hot path does not allocate).
func unfire(holder *entity.Entity, effect string, target entity.ID, root uint64, at num.Millis) {
	fires := holder.Combat.Fires
	for i := len(fires) - 1; i >= 0; i-- {
		f := fires[i]
		if f.Effect == effect && f.Target == target && f.Root == root && f.At == at {
			copy(fires[i:], fires[i+1:])
			fires[len(fires)-1] = entity.TriggerFire{}
			holder.Combat.Fires = fires[:len(fires)-1]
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
	case hookHeal:
		return "OnHealed"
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

// letThrough applies a row's trigger before its hook (rule D3 way 2, 05
// §8.1): a row without trigger event gets every timing; with one, only the
// matching timing (CRIT: a critical hit's OnHit), only when the other
// party carries the condition's status. Then the trigger source's limits:
// within one root event at most once per target (a multi-target skill
// fires it on each target), or once in all when its derived effect acts on
// the holder (trigger.acts_on SELF; ISS-379, 总指挥 2026-12-29); across
// root events not within its interval (the declared icd_ms, else
// trigger.default_icd_ms; cast.TriggerSource). A counting source
// (trigger.counting; ISS-380) is let through on every qualifying hit:
// its interval holds back only the payoff (countComplete), and its call
// is recorded as a step until it pays off. A call let through is recorded
// on the holder.
func (s *Scene) letThrough(t zone.Tick, holder, other *entity.Entity, x *entity.Effect, d *cast.EffectDef, k hookKind, root uint64,
	crit bool, otherHP int64) bool {
	tr := d.Trigger
	switch {
	case tr.Event == "":
	case k == hookTakeHit && tr.Event == combat.TriggerOnTakeHit:
	case k == hookKill && tr.Event == combat.TriggerOnKill:
	case k == hookHit && (tr.Event == combat.TriggerOnHit || tr.Event == combat.TriggerOnCrit && crit):
	case k == hookHeal && tr.Event == combat.TriggerOnHeal:
	default:
		return false
	}
	if !conditionHolds(&tr, other, otherHP) {
		return false
	}
	if k == hookHeal {
		// One window, one fire (总指挥 2026-12-30): a group heal under one
		// root fires the post-heal source once in all, on the first target
		// meeting its condition, not once per target.
		tr.Self = true
	}
	fires := holder.Combat.Fires[:0]
	ok := true
	for _, f := range holder.Combat.Fires {
		if t.At-f.At >= s.retention(f.Effect) {
			continue // forgotten (the slice is reused in place)
		}
		fires = append(fires, f)
		if f.Effect == x.Effect && blocked(f, other.ID, root, t.At, &tr, tr.Counting) {
			ok = false
		}
	}
	if ok {
		fires = append(fires, entity.TriggerFire{Effect: x.Effect, Target: other.ID, Root: root, At: t.At, Step: tr.Counting})
	}
	holder.Combat.Fires = fires
	return ok
}

// blocked reports whether past fire f of a source with trigger tr keeps
// it from firing on target under root at at (rules/combat
// EvaluateTriggers): the same root once per target, or once in all when
// the source acts on its holder (ISS-379); another root (or none) within
// the interval, unless only the counting is asked (stepOnly: a counting
// source's call, ISS-380) or f is a step that did not pay off.
func blocked(f entity.TriggerFire, target entity.ID, root uint64, at num.Millis, tr *cast.Trigger, stepOnly bool) bool {
	if root != 0 && f.Root == root {
		return tr.Self || f.Target == target
	}
	return !stepOnly && !f.Step && at < f.At+tr.Interval
}

// countComplete lets the payoff of holder's counting source effect through
// (api.Context CountComplete; ISS-380, 总指挥 2026-12-29): inside that
// source's hook call, only when no payoff of it under an earlier root is
// within its interval (under the same root the once per target rule of
// letThrough applies); the call's step record becomes its fire. Outside such a call
// (any other row: its interval gated the call) it is always let through.
func (s *Scene) countComplete(t zone.Tick, holder *entity.Entity, effect string) bool {
	c := &s.fight.chain
	d, ok := s.cfg.Skills.Book().Effect(effect)
	if !ok || !d.Trigger.Counting || c.effect != effect {
		return true
	}
	fires, own := holder.Combat.Fires, -1
	for i := range fires {
		f := &fires[i]
		switch {
		case f.Effect != effect:
		case f.Step && f.Root == c.root && f.At == t.At:
			own = i
		case !f.Step && (c.root == 0 || f.Root != c.root) && t.At < f.At+d.Trigger.Interval:
			return false // a payoff of an earlier root within the interval
		}
	}
	if own >= 0 {
		fires[own].Step = false
	}
	return true
}

// retention is how long a fire of effect id is remembered: its interval,
// at least fireRetention.
func (s *Scene) retention(id string) num.Millis {
	if d, ok := s.cfg.Skills.Book().Effect(id); ok {
		return max(fireRetention, d.Trigger.Interval)
	}
	return fireRetention
}

// conditionHolds reports whether trigger tr's condition holds on the
// other party: TARGET_HP_BELOW_<percent> compares otherHP (its HP when
// the condition is judged: after a hit, before a heal) with that share of
// its max HP (P2-F03b); a status condition needs the status; other codes
// are left to the handler.
func conditionHolds(tr *cast.Trigger, other *entity.Entity, otherHP int64) bool {
	if tr.HPBelow > 0 {
		return otherHP*num.BPSScale < stat(other, attr.StatHPMax)*int64(tr.HPBelow)
	}
	if strings.HasPrefix(tr.Condition, conditionHPBelowPrefix) {
		return false // a malformed threshold never holds
	}
	st := conditionStatusOf(tr.Condition)
	return st == "" || other.StacksOf(st, 0) > 0
}

// conditionHPBelowPrefix is the HP-share condition code's prefix.
const conditionHPBelowPrefix = "TARGET_HP_BELOW_"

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

// derivedOK admits one derived effect of e (made inside a hit hook) under
// trigger.rate_per_second (05 §8.1): the excess is dropped (not queued,
// not delayed) and logged with the character, the root and the trigger
// source. Effects at depth 0 always pass.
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
		s.dropped(t, e)
		return errRateCap
	}
	e.Combat.Derived = append(e.Combat.Derived, t.At)
	s.fight.derivedMade++
	return nil
}

// dropped counts and logs a derived effect of e the rate cap dropped.
func (s *Scene) dropped(t zone.Tick, e *entity.Entity) {
	s.fight.derivedDropped++
	if s.cfg.Log == nil {
		return
	}
	s.cfg.Log.Warn(context.Background(), "combat: derived settlement dropped", slog.Uint64("entity", uint64(e.ID)),
		slog.Int64("character_id", int64(e.Character)), slog.Uint64("root_event_id", s.fight.chain.root),
		slog.String("effect", s.fight.chain.effect), slog.String("reason", combat.DropRateCap),
		slog.Int64("at", int64(t.At)), slog.String("map_id", s.cfg.MapID))
}

// DerivedDropped is the number of derived settlements the per-character
// rate cap dropped (05 §8.1).
func (s *Scene) DerivedDropped() uint64 { return s.fight.derivedDropped }
