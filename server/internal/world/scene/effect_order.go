package scene

import (
	"cmp"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// The effect phase's event queue (P2-A05; 02_requirements/05 §4.4,
// TC-ORDER-001; 05_technology/01 §4 item 5). Every entity's container is
// advanced first (status.Container.Update): expired statuses and shields
// leave at once, so nothing that has ended still applies at that instant
// (rules/combat ClassStatusExpire). What fell due is then queued across
// all entities and settled in the fixed order (time due, class, source
// entity, event sequence): damage (DOT ticks, handler ticks) before heals
// (timed heals, HEAL handler ticks), and handler instances' OnExpire last
// as derived events of their instant. Death is settled after the phase
// (the death phase). Each entry carries its instance's root event and
// trigger depth.

// phaseKind is what a queued effect-phase event does.
type phaseKind uint8

const (
	phaseDot phaseKind = iota + 1
	phaseHandlerTick
	phaseRegen
	phaseExpire
)

// phaseEvent is one queued effect-phase event: instance x of holder, its
// tick k (0 for an expiry).
type phaseEvent struct {
	kind   phaseKind
	holder entity.ID
	k      int
	x      entity.Effect
}

// phaseKey is a queued event's place in the fixed order and its index in
// the event buffer; root and depth are the instance's trigger chain.
type phaseKey struct {
	at     num.Millis
	class  int
	source entity.ID
	seq    uint64
	k      int
	root   uint64
	depth  uint8
	idx    int32
}

func comparePhase(a, b phaseKey) int {
	if c := cmp.Compare(a.at, b.at); c != 0 {
		return c
	}
	if c := cmp.Compare(a.class, b.class); c != 0 {
		return c
	}
	if c := cmp.Compare(a.source, b.source); c != 0 {
		return c
	}
	if c := cmp.Compare(a.seq, b.seq); c != 0 {
		return c
	}
	return cmp.Compare(a.k, b.k)
}

// phaseQueue holds the effect phase's events and their keys (reused:
// no allocation in steady state).
type phaseQueue struct {
	evs  []phaseEvent
	keys []phaseKey
}

// effectTicks is the effect phase's container work: every container is
// advanced, the due events settle in the fixed order, ground zones tick.
func (s *Scene) effectTicks(t zone.Tick) {
	q := &s.fight.phase
	q.evs, q.keys = q.evs[:0], q.keys[:0]
	for _, e := range s.ents.All() {
		if e.Alive && (len(e.Combat.Effects) > 0 || len(e.Combat.Shields) > 0) {
			s.collectDue(t, e)
		} else if len(e.Combat.Shields) > 0 {
			e.Combat.Shields = combat.ExpireShields(combat.TargetState{HP: e.Combat.HP, Shields: e.Combat.Shields}, t.At).Shields
		}
	}
	slices.SortFunc(q.keys, comparePhase)
	for _, k := range q.keys {
		s.runPhase(t, &q.evs[k.idx])
	}
	clear(q.evs) // drop references held by the copies (hit counts)
	s.zoneTicks(t)
}

// collectDue advances e's container and queues what fell due.
func (s *Scene) collectDue(t zone.Tick, e *entity.Entity) {
	due := &s.fight.due
	if e.Combat.Update(t.At, due) {
		s.effectsChanged(e)
		s.emitPromoted(t, e)
	}
	for i := range due.Regens {
		s.queuePhase(phaseRegen, e.ID, &due.Regens[i].X, due.Regens[i].K)
	}
	for i := range due.Dots {
		s.queuePhase(phaseDot, e.ID, &due.Dots[i].X, due.Dots[i].K)
	}
	for i := range due.Handlers {
		s.queuePhase(phaseHandlerTick, e.ID, &due.Handlers[i].X, due.Handlers[i].K)
	}
	for i := range due.Ended {
		if due.Ended[i].Handler != "" {
			s.queuePhase(phaseExpire, e.ID, &due.Ended[i], 0)
		}
	}
}

// queuePhase queues one event with its key: the instant it fell due, its
// class and the instance's source and creation sequence.
func (s *Scene) queuePhase(kind phaseKind, holder entity.ID, x *entity.Effect, k int) {
	q := &s.fight.phase
	key := phaseKey{at: phaseAt(kind, x, k), class: s.phaseClass(kind, x), source: x.Source, seq: x.Created, k: k,
		root: x.Root, depth: x.Depth, idx: int32(len(q.evs))}
	q.evs = append(q.evs, phaseEvent{kind: kind, holder: holder, k: k, x: *x})
	q.keys = append(q.keys, key)
}

// phaseAt is the instant an event fell due: tick k of a DOT on its
// schedule, of a handler or timed heal k intervals after application, an
// expiry at its absolute expiry.
func phaseAt(kind phaseKind, x *entity.Effect, k int) num.Millis {
	switch kind {
	case phaseDot:
		return x.Dot.AppliedAt + num.Millis(k)*x.Dot.Interval
	case phaseExpire:
		return x.ExpiresAt
	}
	return x.AppliedAt + num.Millis(k)*x.Interval
}

// phaseClass is an event's class in the fixed order.
func (s *Scene) phaseClass(kind phaseKind, x *entity.Effect) int {
	switch kind {
	case phaseRegen:
		return combat.ClassHeal
	case phaseExpire:
		return combat.ClassDerived
	case phaseHandlerTick:
		if s.cfg.Skills == nil {
			break
		}
		if d, ok := s.cfg.Skills.Book().Effect(x.Effect); ok && d.Kind == kindHeal {
			return combat.ClassHeal
		}
	}
	return combat.ClassDamage
}

// runPhase settles one queued event: ticks only on a holder still alive;
// an ended handler instance gets OnExpire EXPIRE.
func (s *Scene) runPhase(t zone.Tick, ev *phaseEvent) {
	e, ok := s.ents.Get(ev.holder)
	if !ok {
		return
	}
	switch ev.kind {
	case phaseExpire:
		s.handlerEnd(t, e, &ev.x, api.EndExpire)
		return
	}
	if !e.Alive {
		return
	}
	switch ev.kind {
	case phaseDot:
		s.dotTick(t, e, &ev.x)
	case phaseRegen:
		s.regenTick(t, e, &ev.x, ev.k)
	case phaseHandlerTick:
		s.handlerTick(t, e, &ev.x, ev.k)
	}
}
