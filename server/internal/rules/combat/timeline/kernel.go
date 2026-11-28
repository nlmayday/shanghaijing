package timeline

import (
	"errors"
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// ErrInvalid is returned for invalid parameters or inputs.
var ErrInvalid = errors.New("timeline: invalid input")

// Event kinds of the event log.
const (
	EventCast      EventKind = "cast"      // a cast starts (windup begins)
	EventCommit    EventKind = "commit"    // commit point: resource spent, cooldown started
	EventHit       EventKind = "hit"       // one resolved hit
	EventControl   EventKind = "control"   // a control applied (or blocked, see Note)
	EventInterrupt EventKind = "interrupt" // a cast interrupted in its windup
	EventDeath     EventKind = "death"
)

// mpScale stores mana in units of 1e-7 MP so that per-step regeneration
// max MP × MP_REGEN (bps) × step (ms) is exact.
const mpScale = num.BPSScale * num.MillisPerSecond

// StepFromTickHz returns the step length of world_runtime.tick_hz in whole
// milliseconds (floor).
func StepFromTickHz(hz int) num.Millis {
	if hz <= 0 {
		return 0
	}
	d, _ := num.DivFloor(num.MillisPerSecond, int64(hz))
	return num.Millis(d)
}

// Params are the kernel parameters: the step (from world_runtime.tick_hz)
// and the combat and skill formula parameters the kernel calls.
type Params struct {
	FormulaVersion string
	Step           num.Millis
	Combat         combat.Params
	Skill          skill.Params
}

// Validate checks the parameters.
func (p Params) Validate() error {
	if p.FormulaVersion == "" || p.Step <= 0 {
		return fmt.Errorf("%w: formula version and a positive step required", ErrInvalid)
	}
	if err := p.Combat.Validate(); err != nil {
		return err
	}
	return p.Skill.Validate()
}

// cast is a cast in progress.
type cast struct {
	c     skill.Contract
	st    skill.CastState
	basic bool
}

// unit is one combatant's mutable run state; it never escapes Run.
type unit struct {
	c          *Combatant
	snap       attr.Snapshot
	hp         int64
	mp, mpMax  int64 // mpScale units
	regen      int64 // mpScale units per step
	cooldowns  map[build.SkillID]num.Millis
	basicReady num.Millis
	cast       *cast
	stunned    num.Millis // hard control ends at this time
	ctl        combat.ControlState
	bd         Breakdown
	dead       bool
}

func snapshotOf(pn attr.Panel) attr.Snapshot {
	s := attr.Snapshot{PanelVersion: pn.Version, Layer: attr.LayerCombat}
	for id, v := range pn.Stats {
		if i, ok := id.Index(); ok {
			s.Values[i] = v.Effective
		}
	}
	return s
}

func stat(s *attr.Snapshot, id attr.StatID) int64 {
	i, _ := id.Index()
	return s.Values[i]
}

func newUnit(p Params, c *Combatant) (*unit, error) {
	if c.ID == "" {
		return nil, fmt.Errorf("%w: combatant without ID", ErrInvalid)
	}
	u := &unit{c: c, snap: snapshotOf(c.Panel), cooldowns: map[build.SkillID]num.Millis{}}
	u.hp = stat(&u.snap, attr.StatHPMax)
	if u.hp <= 0 {
		return nil, fmt.Errorf("%w: combatant %s without HP", ErrInvalid, c.ID)
	}
	mp := stat(&u.snap, attr.StatMPMax)
	u.mpMax, u.mp = mp*mpScale, mp*mpScale
	u.regen = mp * stat(&u.snap, attr.StatMPRegen) * int64(p.Step)
	u.bd = Breakdown{CombatantID: c.ID, DamageBySource: map[string]int64{}}
	return u, nil
}

// runState is the state of one Run call.
type runState struct {
	p      Params
	sc     Scenario
	units  []*unit
	events []Event
	step   []Event // events of the current step, sorted before appending
	seq    uint64
	hitSeq uint64
	s      contract.Streams
}

// pendingHit is a committed hit waiting for resolution in the order key.
type pendingHit struct {
	from, to *unit
	c        skill.Contract
	seq      uint64
}

func (r *runState) emit(e Event) {
	r.seq++
	e.Seq = r.seq
	r.step = append(r.step, e)
}

// OrderKeyOf maps an event to the P0-A06 stable order key: casts and
// commits are ClassCommit, hits, controls and interrupts ClassDamage,
// deaths ClassDeath.
func OrderKeyOf(e Event) combat.OrderKey {
	class := combat.ClassDamage
	switch e.Kind {
	case EventCast, EventCommit:
		class = combat.ClassCommit
	case EventDeath:
		class = combat.ClassDeath
	}
	return combat.OrderKey{At: e.At, Class: class, Source: e.Source, Seq: e.Seq}
}

func (r *runState) flush() {
	slices.SortStableFunc(r.step, func(a, b Event) int { return combat.CompareOrder(OrderKeyOf(a), OrderKeyOf(b)) })
	r.events = append(r.events, r.step...)
	r.step = r.step[:0]
}

// Run simulates one scenario (P0-A13). Each step of Params.Step, in order:
// idle combatants start a cast by their policy; casts advance and commit
// (resource and cooldown at the commit point); committed hits resolve in the
// stable event order through combat.ResolveHit and ApplyDamage, applying
// controls and interrupts; deaths end the run. Every event time is a
// multiple of the step. All combatants are in range (distance is P0-A14).
func Run(p Params, sc Scenario, cs []Combatant) (Result, error) {
	if err := p.Validate(); err != nil {
		return Result{}, err
	}
	if sc.TimeLimit <= 0 || len(cs) < 2 {
		return Result{}, fmt.Errorf("%w: time limit and two combatants required", ErrInvalid)
	}
	r := &runState{p: p, sc: sc, s: contract.PlatformStreams{}}
	order := make([]*Combatant, len(cs))
	for i := range cs {
		order[i] = &cs[i]
	}
	slices.SortFunc(order, func(a, b *Combatant) int {
		if a.ID < b.ID {
			return -1
		}
		if a.ID > b.ID {
			return 1
		}
		return 0
	})
	for _, c := range order {
		u, err := newUnit(p, c)
		if err != nil {
			return Result{}, err
		}
		r.units = append(r.units, u)
	}
	for t := num.Millis(0); t <= sc.TimeLimit; t += p.Step {
		if t > 0 {
			r.regen()
		}
		if err := r.tick(t); err != nil {
			return Result{}, err
		}
		r.flush()
		if res, done := r.finished(t); done {
			return res, nil
		}
	}
	return r.result(EndTimeout, sc.TimeLimit, -1), nil
}

func (r *runState) regen() {
	for _, u := range r.units {
		if !u.dead {
			u.mp = min(u.mp+u.regen, u.mpMax)
		}
	}
}

// tick runs one step at time t.
func (r *runState) tick(t num.Millis) error {
	for _, u := range r.units {
		if !u.dead && u.cast == nil && t >= u.stunned {
			r.choose(u, t)
		}
	}
	var hits []pendingHit
	for _, u := range r.units {
		if u.dead || u.cast == nil {
			continue
		}
		step := skill.StepCast(u.cast.c, u.cast.st, t)
		u.cast.st = step.State
		if step.Commit {
			if h, ok := r.commit(u, t); ok {
				hits = append(hits, h)
			}
		}
		if step.Done {
			u.cast = nil
		}
	}
	for _, h := range hits {
		if err := r.resolve(h, t); err != nil {
			return err
		}
	}
	for _, u := range r.units {
		if !u.dead && u.hp <= 0 {
			u.dead = true
			r.emit(Event{At: t, Kind: EventDeath, Source: u.c.ID})
		}
	}
	return nil
}

// target is the first living enemy in ID order.
func (r *runState) target(u *unit) *unit {
	for _, o := range r.units {
		if o.c.Side != u.c.Side && !o.dead {
			return o
		}
	}
	return nil
}

func (r *runState) ready(u *unit, c skill.Contract, t num.Millis) bool {
	return c.SkillID != "" && t >= u.cooldowns[c.SkillID] && u.mp >= c.Cost*mpScale
}

// candidates lists the active skills in policy order.
func candidates(c *Combatant) []skill.Contract {
	all := append(slices.Clone(c.SkillBar), c.SoulAbilities...)
	if c.Policy.Kind != PolicyPriority || len(c.Policy.Priority) == 0 {
		return all
	}
	var out []skill.Contract
	for _, id := range c.Policy.Priority {
		if i := slices.IndexFunc(all, func(s skill.Contract) bool { return s.SkillID == id }); i >= 0 {
			out = append(out, all[i])
		}
	}
	return out
}

// choose starts the first ready skill by policy, else the basic attack.
func (r *runState) choose(u *unit, t num.Millis) {
	if r.target(u) == nil {
		return
	}
	for _, c := range candidates(u.c) {
		if r.ready(u, c, t) {
			u.cast = &cast{c: c, st: skill.StartCast(c, t)}
			r.emit(Event{At: t, Kind: EventCast, Source: u.c.ID, Skill: c.SkillID})
			return
		}
	}
	b := u.c.BasicAttack
	if b.SkillID == "" || t < u.basicReady {
		return
	}
	interval := skill.BasicInterval(r.p.Skill, b.Cooldown, num.BPS(stat(&u.snap, attr.StatAttackSpeed)), 0)
	u.basicReady = t + interval
	u.cast = &cast{c: b, st: skill.StartCast(b, t), basic: true}
	r.emit(Event{At: t, Kind: EventCast, Source: u.c.ID, Skill: b.SkillID})
}

// commit spends the resource, starts the cooldown and queues the hit.
func (r *runState) commit(u *unit, t num.Millis) (pendingHit, bool) {
	c := u.cast.c
	if !u.cast.basic {
		u.mp -= c.Cost * mpScale
		u.bd.ResourceSpent += c.Cost
		u.cooldowns[c.SkillID] = skill.CooldownEnd(r.p.Skill, c, num.BPS(stat(&u.snap, attr.StatCooldownReduction)), t)
	}
	r.emit(Event{At: t, Kind: EventCommit, Source: u.c.ID, Skill: c.SkillID})
	to := r.target(u)
	if to == nil || (c.Coefficient == 0 && c.FlatValue == 0 && len(c.ApplyEffectIDs) == 0) {
		return pendingHit{}, false
	}
	r.hitSeq++
	return pendingHit{from: u, to: to, c: c, seq: r.hitSeq}, true
}

// resolve runs one hit through the single damage pipeline and applies its
// controls.
func (r *runState) resolve(h pendingHit, t num.Millis) error {
	if h.to.dead {
		return nil
	}
	if h.c.Coefficient != 0 || h.c.FlatValue != 0 {
		hit, err := combat.ResolveHit(r.p.Combat, combat.HitInput{
			EventID: r.sc.Seed, HitSeq: h.seq, Attacker: h.from.snap, Target: h.to.snap, TargetAnchors: h.to.c.Anchors,
			Skill: h.c.SkillID, Coefficient: h.c.Coefficient, FlatDamage: h.c.FlatValue, DamageType: h.c.DamageType,
			Scene: r.sc.Scene, Blockable: h.c.Blockable, CanCrit: true,
		}, r.s)
		if err != nil {
			return fmt.Errorf("timeline: hit %s→%s: %w", h.from.c.ID, h.to.c.ID, err)
		}
		dmg, err := combat.ApplyDamage(r.p.Combat, hit, combat.TargetState{HP: h.to.hp})
		if err != nil {
			return err
		}
		h.to.hp = dmg.Target.HP
		h.from.bd.TotalDamage += dmg.HPDamage
		h.from.bd.DamageBySource[string(h.c.SkillID)] += dmg.HPDamage
		r.emit(Event{At: t, Kind: EventHit, Source: h.from.c.ID, Target: h.to.c.ID, Skill: h.c.SkillID, Hit: hit, Damage: dmg})
	}
	for _, id := range h.c.ApplyEffectIDs {
		if err := r.control(h, id, t); err != nil {
			return err
		}
	}
	return nil
}

// control applies one control effect of a hit and interrupts a windup.
func (r *runState) control(h pendingHit, statusID string, t num.Millis) error {
	res, st, err := combat.ApplyControl(r.p.Combat, combat.ControlInput{
		StatusID: statusID, Base: h.c.Duration, Tenacity: num.BPS(stat(&h.to.snap, attr.StatTenacity)), At: t,
	}, h.to.ctl)
	if err != nil {
		return err
	}
	h.to.ctl = st
	r.emit(Event{At: t, Kind: EventControl, Source: h.from.c.ID, Target: h.to.c.ID, Skill: h.c.SkillID, Note: statusID + ":" + res.Reason})
	if res.Applied && res.Duration > 0 {
		h.from.bd.ControlApplied += res.Duration
		h.to.stunned = max(h.to.stunned, t+res.Duration)
	}
	cs := h.to.cast
	if cs == nil || cs.basic || res.InterruptPower == 0 {
		return nil
	}
	ir, err := combat.Interrupt(r.p.Combat, combat.InterruptInput{
		Phase: phaseOf(cs), Interruptible: cs.c.Interruptible, InterruptImmune: cs.c.InterruptImmune,
		CastStability: cs.c.CastStability, Power: res.InterruptPower, Cost: cs.c.Cost, BaseCooldown: cs.c.Cooldown,
	})
	if err != nil {
		return err
	}
	if !ir.Interrupted {
		return nil
	}
	h.to.mp -= ir.MPCost * mpScale
	h.to.bd.ResourceSpent += ir.MPCost
	h.to.cooldowns[cs.c.SkillID] = t + ir.Cooldown
	h.to.cast = nil
	r.emit(Event{At: t, Kind: EventInterrupt, Source: h.to.c.ID, Target: h.from.c.ID, Skill: cs.c.SkillID, Note: ir.Reason})
	return nil
}

func phaseOf(c *cast) combat.CastPhase {
	if c.st.Committed {
		return combat.PhaseCommitted
	}
	return combat.PhaseWindup
}

// finished ends the run when a side has no living combatant.
func (r *runState) finished(t num.Millis) (Result, bool) {
	alive := map[int]bool{}
	sides := map[int]bool{}
	for _, u := range r.units {
		sides[u.c.Side] = true
		if !u.dead {
			alive[u.c.Side] = true
		}
	}
	if len(alive) == len(sides) {
		return Result{}, false
	}
	winner := -1
	if len(alive) == 1 {
		for s := range alive {
			winner = s
		}
	}
	return r.result(EndKill, t, winner), true
}

func (r *runState) result(reason EndReason, d num.Millis, winner int) Result {
	out := Result{
		RuleVersion: r.sc.RuleVersion, ConfigHash: r.sc.ConfigHash, Seed: r.sc.Seed, Events: r.events,
		EndReason: reason, Duration: d, WinnerSide: winner,
		ReplayID: fmt.Sprintf("%s/%s/%s/%d", r.p.FormulaVersion, r.sc.RuleVersion, r.sc.ConfigHash, r.sc.Seed),
	}
	for _, u := range r.units {
		out.Breakdown = append(out.Breakdown, u.bd)
	}
	return out
}
