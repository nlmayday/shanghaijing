package ai

import (
	"errors"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
)

// errBlocked: no straight line and no pather.
var errBlocked = errors.New("ai: straight line blocked")

// thinks reports a living monster with skills (one with AI).
func thinks(e *entity.Entity) bool {
	return e.Kind == entity.Monster && e.Alive && len(e.Mob.Skills) > 0
}

// Step implements the AI phase: up to Budget monsters are decided, in
// entity order starting after the last one decided the previous tick.
func (b *Brain) Step(h Host, now num.Millis) {
	all := h.All()
	if len(all) == 0 {
		return
	}
	first := 0
	for first < len(all) && all[first].ID < b.cursor {
		first++
	}
	n := 0
	for k := 0; k < len(all) && n < b.rules.Budget; k++ {
		e := all[(first+k)%len(all)]
		if !thinks(e) {
			continue
		}
		b.decide(h, e, now)
		b.cursor = e.ID + 1
		n++
	}
}

func (b *Brain) decide(h Host, e *entity.Entity, now num.Millis) {
	switch e.Mob.State {
	case entity.MobIdle:
		b.scan(h, e, now)
		if e.Mob.State == entity.MobIdle && len(e.Mob.Patrol) > 0 {
			b.patrol(e, now)
		}
	case entity.MobChase:
		b.chase(h, e, now)
	case entity.MobReturn:
		b.walkHome(h, e, now)
	}
}

// Hit implements threat from damage (10 §4: H gains the effective HP
// damage); a returning monster gathers none.
func (b *Brain) Hit(h Host, m, src *entity.Entity, hpDamage int64, now num.Millis) {
	b.HitBy(h, m, src, hpDamage, num.RatioOne, now)
}

// HitBy is Hit with the attacker class's hit threat factor (10 §4: 镇岳
// skill hits ×3; P2-A06).
func (b *Brain) HitBy(h Host, m, src *entity.Entity, hpDamage int64, factor num.RatioFP, now num.Millis) {
	if !thinks(m) || m.Returning() {
		return
	}
	b.phase(h, m) // the hit may cross a boss phase threshold (10 §5)
	if src.Kind != entity.Player || entity.Apart(m, src) {
		return
	}
	i := b.enter(h, m, src)
	m.Mob.Threat[i].Threat += combat.ThreatOfHit(hpDamage, factor)
	if hpDamage > 0 && m.Mob.FirstHit == 0 {
		m.Mob.FirstHit = src.ID
	}
	if m.Mob.State == entity.MobIdle {
		b.engage(m, now)
	}
}

// scan pulls every player inside the aggro radius (not in a safe zone); a
// personal quest unit only its owner (entity.Apart, P2-A20).
func (b *Brain) scan(h Host, e *entity.Entity, now num.Millis) {
	r := int64(e.Mob.Aggro)
	for _, p := range h.All() {
		if p.Kind == entity.Player && p.Alive && !entity.Apart(e, p) && !h.InSafeZone(p.Move.Pos()) &&
			geom.Dist2(p.Move.Pos(), e.Move.Pos()) <= r*r {
			b.enter(h, e, p)
		}
	}
	if len(e.Mob.Threat) > 0 {
		b.engage(e, now)
		b.chase(h, e, now)
	}
}

// enter returns p's row of e's threat table, adding it (and putting p in
// combat) when it is new.
func (b *Brain) enter(h Host, e, p *entity.Entity) int {
	for i, t := range e.Mob.Threat {
		if t.Source == p.ID {
			return i
		}
	}
	e.Mob.Threat = append(e.Mob.Threat, entity.ThreatEntry{Source: p.ID})
	h.Engaged(e, p)
	return len(e.Mob.Threat) - 1
}

func (b *Brain) engage(e *entity.Entity, now num.Millis) {
	m := &e.Mob
	if len(m.Patrol) > 0 && m.State == entity.MobIdle {
		e.Home.Pos = e.Move.Pos() // leaves the route here, comes back here (03_content/10 §5.1)
	}
	m.State, m.DecayAt, m.Out = entity.MobChase, now+b.rules.Threat.DecayInterval, false
	m.StuckPos, m.StuckSince, m.PathAt = e.Move.Pos(), now, now-b.rules.Repath
	m.Slot, m.SlotWalk = 0, false
}

// chase keeps the threat table, gives up when it must, and walks to or
// strikes the top target.
func (b *Brain) chase(h Host, e *entity.Entity, now num.Millis) {
	b.decay(e, now)
	b.prune(h, e)
	if len(e.Mob.Threat) == 0 || b.outTooLong(e, now) {
		b.goHome(h, e, now, false)
		return
	}
	tgt := b.pick(h, e)
	if e.Cast.Active {
		b.still(e, now)
		return
	}
	// A ranged skill behind a wall is out of reach like one out of range
	// (ISS-358): the monster walks its path towards the target and strikes
	// once the line is clear. The path leads round the blocker, so every
	// step makes progress; a standable slot always sees the target.
	clear := !h.SightBlocked(e.Move.Pos(), tgt.Move.Pos())
	in, finite := b.skillRange(h, e, tgt.Move.Pos(), clear, now)
	inReach := finite && reaches(e, tgt.Move.Pos(), in, clear)
	goal, slotted := tgt.Move.Pos(), false
	if inReach && b.rules.Spread.Slots > 0 {
		goal, slotted = b.spreadGoal(h, e, tgt, in.Range)
	}
	if inReach && !slotted {
		b.strike(h, e, tgt, clear, now)
		return
	}
	// Out of every reach: only a skill of unlimited reach can start; the
	// monster stops for it once it started, and otherwise keeps walking.
	if !inReach && b.castBest(h, e, tgt, clear, now) {
		b.halt(e)
		b.still(e, now)
		return
	}
	if slotted != e.Mob.SlotWalk { // the path leads to the wrong place now
		e.Mob.SlotWalk = slotted
		e.Mob.PathAt -= b.rules.Repath
	}
	if !b.follow(e, goal, now) {
		if slotted { // the slot cannot be reached: strike from here
			b.strike(h, e, tgt, clear, now)
			return
		}
		b.goHome(h, e, now, true)
		return
	}
	if b.stuck(e, now) {
		b.goHome(h, e, now, true)
	}
}

// strike stops and, once the rank attack interval has passed (10 §2,
// recorded by the cast machine), casts its chosen skill on tgt.
func (b *Brain) strike(h Host, e, tgt *entity.Entity, clear bool, now num.Millis) {
	b.halt(e)
	b.still(e, now)
	e.Mob.SlotWalk = false
	b.castBest(h, e, tgt, clear, now)
}

// spreadGoal is where a monster inside its range goes: its slot when it is
// crowded and not yet there, otherwise (the target's position, false) and
// it strikes where it stands.
func (b *Brain) spreadGoal(h Host, e, tgt *entity.Entity, rng num.Millimetres) (geom.Pt, bool) {
	if e.Mob.Slot == 0 && !b.crowded(h, e, tgt) {
		return tgt.Move.Pos(), false
	}
	p, ok := b.slotPoint(h, e, tgt, rng)
	if !ok || e.Move.Pos() == p {
		return tgt.Move.Pos(), false
	}
	return b.via(e, tgt, p, rng), true
}

func (b *Brain) decay(e *entity.Entity, now num.Millis) {
	m := &e.Mob
	iv := b.rules.Threat.DecayInterval
	if now < m.DecayAt {
		return
	}
	n := int64((now-m.DecayAt)/iv) + 1
	for i := range m.Threat {
		m.Threat[i].Threat = combat.DecayThreat(b.rules.Threat, m.Threat[i].Threat, n)
	}
	m.DecayAt += num.Millis(n) * iv
}

// prune drops rows whose player left the map, died, stands in a safe zone
// or is beyond the chase distance from the monster's home.
func (b *Brain) prune(h Host, e *entity.Entity) {
	m := &e.Mob
	kept := m.Threat[:0]
	for _, t := range m.Threat {
		p, ok := h.Entity(t.Source)
		if ok && p.Alive && !h.InSafeZone(p.Move.Pos()) && within(e.Home.Pos, p.Move.Pos(), m.Leash) {
			kept = append(kept, t)
		} else if t.Source == m.Target {
			m.Target = 0
		}
	}
	m.Threat = kept
}

// outTooLong: the monster has been outside its pool's return circle for
// OutOfZone.
func (b *Brain) outTooLong(e *entity.Entity, now num.Millis) bool {
	m := &e.Mob
	if e.Home.ReturnRadius <= 0 || b.inZone(e) {
		m.Out = false
		return false
	}
	if !m.Out {
		m.Out, m.OutSince = true, now
		return false
	}
	return now-m.OutSince >= b.rules.OutOfZone
}

// pick is the target after the hysteresis rule: the highest threat (the
// earliest row on ties) replaces the current target only above its
// threat × (1 + SwitchBPS).
func (b *Brain) pick(h Host, e *entity.Entity) *entity.Entity {
	m := &e.Mob
	best, cur := 0, -1
	for i, t := range m.Threat {
		if t.Threat > m.Threat[best].Threat {
			best = i
		}
		if t.Source == m.Target {
			cur = i
		}
	}
	if cur < 0 || (best != cur && combat.TakesOver(b.rules.Threat, m.Threat[cur].Threat, m.Threat[best].Threat)) {
		m.Target = m.Threat[best].Source
	}
	p, _ := h.Entity(m.Target)
	return p
}

// follow walks towards goal, re-pathing at most every Repath; false when
// no path exists.
func (b *Brain) follow(e *entity.Entity, goal geom.Pt, now num.Millis) bool {
	m := &e.Mob
	if e.Move.Moving() && now-m.PathAt < b.rules.Repath {
		return true
	}
	return b.walk(e, goal, now)
}

func (b *Brain) walk(e *entity.Entity, goal geom.Pt, now num.Millis) bool {
	m := &e.Mob
	wps, err := b.path(e.Move.Pos(), goal)
	if err != nil || len(wps) < 2 {
		return false
	}
	m.MoveSeq++
	if r := e.Move.Path(m.MoveSeq, wps[1:], b.terr, e.Lock()); r.Outcome == move.Rejected {
		return false
	}
	m.PathAt, m.PathGoal = now, goal
	return true
}

func (b *Brain) path(a, goal geom.Pt) ([]geom.Pt, error) {
	var err error
	if b.pather != nil {
		b.wps, err = b.pather.Path(a, goal, b.wps[:0])
		return b.wps, err
	}
	if b.terr.SegmentBlocked(a, goal) {
		return nil, errBlocked
	}
	b.wps = append(b.wps[:0], a, goal)
	return b.wps, nil
}

// stuck: the position has not changed for the stuck time.
func (b *Brain) stuck(e *entity.Entity, now num.Millis) bool {
	m := &e.Mob
	if p := e.Move.Pos(); p != m.StuckPos {
		m.StuckPos, m.StuckSince = p, now
		return false
	}
	return now-m.StuckSince >= b.rules.Stuck
}

// still restarts the stuck clock (the monster is striking, not stuck).
func (b *Brain) still(e *entity.Entity, now num.Millis) {
	e.Mob.StuckPos, e.Mob.StuckSince = e.Move.Pos(), now
}

func (b *Brain) halt(e *entity.Entity) {
	if e.Move.Moving() {
		e.Mob.MoveSeq++
		e.Move.Stop(e.Mob.MoveSeq, e.Move.Facing())
	}
}

// goHome leaves combat (10 §4): the cast is cancelled, threat and first
// hit are cleared and HP is full again; the monster walks home taking no
// damage, or, when it gave up because it could not move (abnormal
// recovery), is put home at once.
func (b *Brain) goHome(h Host, e *entity.Entity, now num.Millis, abnormal bool) {
	h.Abort(e)
	h.GaveUp(e)
	m := &e.Mob
	m.Threat, m.Target, m.FirstHit, m.Out = m.Threat[:0], 0, 0, false
	if m.Phase > 1 { // back to phase 1: say so, threshold 0 (P2-S07g)
		h.PhaseEntered(e, 1, b.phaseCount(), 0)
	}
	m.State, m.Phase = entity.MobReturn, 0
	hp, _ := e.Stats.Get(attr.StatHPMax)
	e.Combat.HP = hp
	e.Combat.Reset()
	b.still(e, now)
	if abnormal {
		b.arrive(h, e, true)
		return
	}
	b.halt(e) // drop the chase path: it still leads to the target given up on
	b.walkHome(h, e, now)
}

// walkHome walks a returning monster home; stuck or without a path it is
// put home.
func (b *Brain) walkHome(h Host, e *entity.Entity, now num.Millis) {
	switch {
	case e.Move.Pos() == e.Home.Pos:
		b.arrive(h, e, false)
	case b.stuck(e, now):
		b.arrive(h, e, true)
	case !e.Move.Moving() && !b.walk(e, e.Home.Pos, now):
		b.arrive(h, e, true)
	}
}

func (b *Brain) arrive(h Host, e *entity.Entity, place bool) {
	b.halt(e)
	if place {
		h.Place(e, e.Home.Pos)
	}
	e.Mob.State = entity.MobIdle
}

// within: distance at most r (0 = not limited), edge inside.
func within(a, c geom.Pt, r num.Millimetres) bool {
	return r <= 0 || geom.Dist2(a, c) <= int64(r)*int64(r)
}
