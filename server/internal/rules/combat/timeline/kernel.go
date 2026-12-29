package timeline

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// ErrInvalid is returned for invalid parameters or inputs.
var ErrInvalid = errors.New("timeline: invalid input")

// Event kinds of the event log.
const (
	EventCast      EventKind = "cast"      // a cast starts (windup begins)
	EventCommit    EventKind = "commit"    // commit point: resource spent, cooldown started
	EventHit       EventKind = "hit"       // one resolved hit (skill, basic, tick or derived)
	EventControl   EventKind = "control"   // a control applied (or blocked, see Note)
	EventInterrupt EventKind = "interrupt" // a cast interrupted in its windup
	EventResource  EventKind = "resource"  // a resource gained or consumed: Note "ID:+n=stacks" or "ID:-n=stacks"
	EventShield    EventKind = "shield"    // a shield created (Shield holds the result)
	EventHeal      EventKind = "heal"      // a heal or lifesteal (Heal holds the result)
	EventDeath     EventKind = "death"
	EventStatus    EventKind = "status" // a buff or debuff applied: Note "effectID:value"
	EventMana      EventKind = "mana"   // mana restored by a node: Note "mp:+n"
	// Space only (P1-A21).
	EventMove     EventKind = "move"     // a combatant's walking changed: Note the intent ("stop" when it halts), Pos where
	EventDisplace EventKind = "displace" // a displacement (dash, knockback) from Pos to To; Skill the cause
	EventDodge    EventKind = "dodge"    // Source left Target's warned area during the windup of Skill (05 §4.4 有效躲避)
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
	Metrics        MetricParams // indicator windows (P0-A15)
	Attr           attr.Params  // folds conditional sources of combatant snapshots
}

// Validate checks the parameters.
func (p Params) Validate() error {
	if p.FormulaVersion == "" || p.Step <= 0 {
		return fmt.Errorf("%w: formula version and a positive step required", ErrInvalid)
	}
	if err := p.Combat.Validate(); err != nil {
		return err
	}
	if err := p.Metrics.validate(); err != nil {
		return err
	}
	return p.Skill.Validate()
}

// cast is a cast in progress.
type cast struct {
	c     skill.Contract
	st    skill.CastState
	basic bool
	aim   *aim      // the hit area fixed at the start (Space, geometric skills)
	dash  *dashPlan // the displacement settled for this step's commit (Space)
}

// unit is one combatant's mutable run state; it never escapes Run.
type unit struct {
	c          *Combatant
	snap       attr.Snapshot // current snapshot: base plus the attribute buffs held
	base       attr.Snapshot // the combatant's own snapshot (conditional sources unfolded)
	plain      attr.Snapshot // base folded with the scenario conditions, no buffs
	rebuilds   uint64        // re-aggregations so far (panel version offset)
	nodeFired  map[string]num.Millis
	hp         int64
	shields    []combat.Shield
	mp, mpMax  int64 // mpScale units
	regen      int64 // mpScale units per step
	cooldowns  map[build.SkillID]num.Millis
	basicReady num.Millis
	casts      []*cast
	stunned    num.Millis // hard control ends at this time
	ctl        combat.ControlState
	triggers   combat.TriggerState
	commits    map[build.SkillID]num.Millis // last commit time per skill (take-hit gains)
	cdrFired   map[int]num.Millis           // last firing per cooldown rule
	windowUsed map[string]bool              // take-hit windows already used
	recovery   combat.RecoveryWindow
	defs       []combat.StatusDef    // status dictionary rows of Mechanics.Resources
	statuses   []combat.ActiveStatus // statuses on this unit (the kernel's effect container)
	dots       []dotState            // DOT instances on this unit
	bd         Breakdown
	dead       bool
	skills     []skill.Contract // skill bar then soul abilities, fixed for the run
	cands      []skill.Contract // candidates(c), fixed for the run
	body                        // position and movement (Space only, P1-A21)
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

func newUnit(p Params, sc Scenario, c *Combatant) (*unit, error) {
	if c.ID == "" {
		return nil, fmt.Errorf("%w: combatant without ID", ErrInvalid)
	}
	if c.StartAt < 0 || c.StartAt%p.Step != 0 {
		return nil, fmt.Errorf("%w: combatant %s StartAt %d not a non-negative multiple of the step %d", ErrInvalid, c.ID, c.StartAt, p.Step)
	}
	defs, err := c.Mechanics.validate(p.Combat)
	if err != nil {
		return nil, err
	}
	if err := c.Mechanics.validateBuffs(p.Combat); err != nil {
		return nil, err
	}
	snap := snapshotOf(c.Panel)
	base := snap
	if c.Snapshot != nil {
		var err error
		base = *c.Snapshot
		if snap, err = attr.ApplyConditions(p.Attr, *c.Snapshot, attr.Context{Conditions: sc.Conditions}); err != nil {
			return nil, fmt.Errorf("timeline: combatant %s conditions: %w", c.ID, err)
		}
	}
	u := &unit{c: c, snap: snap, base: base, plain: snap, defs: defs, cooldowns: map[build.SkillID]num.Millis{}, nodeFired: map[string]num.Millis{},
		commits: map[build.SkillID]num.Millis{}, cdrFired: map[int]num.Millis{}, windowUsed: map[string]bool{}}
	// The skill lists depend only on the combatant, which a run never
	// changes: build them once instead of every step (the duel hot path).
	u.skills, u.cands = allSkills(c), candidates(c)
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
	// assumed lists target statuses the scenario treats as always present.
	assumed  map[string]bool
	counters map[counterKey]int // hits-per-stack progress of gain rules
	sp       *spaceState        // positions and terrain; nil without Space (P0 kernel)
}

// pendingHit is a committed hit waiting for resolution in the order key.
type pendingHit struct {
	from, to *unit
	c        skill.Contract
	seq      uint64
	ordinal  int        // target order within the cast (0 = first target)
	count    int        // targets the cast hits
	cast     *castState // shared by every hit of one cast
}

// castState is what the hits of one multi-target cast share: the stacks of
// the caster's own resources, read and consumed once at the first target
// (剑气 consumed by 剑气回环 counts for every target it hits).
type castState struct {
	ownStacks map[int]int
}

func (r *runState) emit(e Event) {
	r.seq++
	e.Seq = r.seq
	r.step = append(r.step, e)
}

// OrderKeyOf maps an event to the P0-A06 stable order key: casts, commits
// and shields are ClassCommit, deaths ClassDeath, the rest ClassDamage.
func OrderKeyOf(e Event) combat.OrderKey {
	class := combat.ClassDamage
	switch e.Kind {
	case EventCast, EventCommit, EventShield:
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

// Run simulates one scenario (P0-A13, P0-A14). Each step of Params.Step, in
// order: DOT ticks (combat.DotTick), then expiry of statuses, DOTs and
// shields; idle combatants start casts by their
// policy (one cast at a time, or with IgnoreWindupGaps every ready skill and
// the basic attack independently); casts advance and commit (resource,
// cooldown and self shields at the commit point); committed hits resolve in
// the stable event order through combat.ResolveHit and ApplyDamage with the
// mechanics' modifiers, gains, cooldown rules, controls, interrupts and
// triggers; deaths end the run. Every event time is a multiple of the step.
// Without Space, Distance only matters through Mechanics.Distance; with
// Space (P1-A21) intents are decided before casts start, free units walk
// after, casts need their target in range and sight, hits are judged at the
// commit point by position, and objective presence accrues at the end of
// the step (space.go, move.go, reach.go).
func Run(p Params, sc Scenario, cs []Combatant) (Result, error) {
	r, err := newRun(p, sc, cs)
	if err != nil {
		return Result{}, err
	}
	return r.loop()
}

// newRun validates the inputs and builds the run state (units in ID order).
func newRun(p Params, sc Scenario, cs []Combatant) (*runState, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	if sc.TimeLimit <= 0 || len(cs) < 2 {
		return nil, fmt.Errorf("%w: time limit and two combatants required", ErrInvalid)
	}
	r := &runState{p: p, sc: sc, s: contract.PlatformStreams{}, assumed: map[string]bool{}, counters: map[counterKey]int{}}
	for _, id := range sc.AssumeTarget {
		r.assumed[id] = true
	}
	order := make([]*Combatant, len(cs))
	for i := range cs {
		order[i] = &cs[i]
	}
	slices.SortFunc(order, func(a, b *Combatant) int { return strings.Compare(a.ID, b.ID) })
	for _, c := range order {
		u, err := newUnit(p, sc, c)
		if err != nil {
			return nil, err
		}
		r.units = append(r.units, u)
	}
	if sc.Space != nil {
		sp, err := newSpace(sc.Space)
		if err != nil {
			return nil, err
		}
		if err := sp.place(r.units); err != nil {
			return nil, err
		}
		r.sp = sp
	}
	return r, nil
}

// loop advances the run step by step until a side falls or time runs out.
func (r *runState) loop() (Result, error) {
	p, sc := r.p, r.sc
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
	if err := r.periodic(t); err != nil {
		return err
	}
	if err := r.expire(t); err != nil {
		return err
	}
	if r.sp != nil {
		r.decide(t)
	}
	for _, u := range r.units {
		if !u.dead && t >= u.stunned {
			r.choose(u, t)
		}
	}
	if r.sp != nil {
		r.walk(t)
	}
	hits, err := r.advance(t)
	if err != nil {
		return err
	}
	if err := r.resolveStep(hits, t); err != nil {
		return err
	}
	for _, u := range r.units {
		if !u.dead && !u.c.Undying && u.hp <= 0 {
			u.dead = true
			r.emit(Event{At: t, Kind: EventDeath, Source: u.c.ID})
		}
	}
	if r.sp != nil {
		r.accrue()
	}
	return nil
}

// due is a cast reaching its commit point in the current step.
type due struct {
	u  *unit
	cs *cast
}

// advance steps every cast in progress and commits those at their commit
// point, returning the hits they queue. With Space the step's
// displacements are settled first on the positions before any of them,
// every commit judges on those positions, and the landings take effect
// together after the last commit (ISS-177, DEC-2026-154①; dashes.go).
func (r *runState) advance(t num.Millis) ([]pendingHit, error) {
	var commits []due
	for _, u := range r.units {
		if u.dead {
			continue
		}
		kept := u.casts[:0]
		for _, cs := range u.casts {
			step := skill.StepCast(cs.c, cs.st, t)
			cs.st = step.State
			if step.Commit {
				commits = append(commits, due{u: u, cs: cs})
			}
			if !step.Done {
				kept = append(kept, cs)
			}
		}
		u.casts = kept
	}
	r.planDashes(commits, t)
	var hits []pendingHit
	for _, d := range commits {
		hs, err := r.commit(d.u, d.cs, t)
		if err != nil {
			return nil, err
		}
		hits = append(hits, hs...)
	}
	r.landDashes(commits)
	return hits, nil
}

// target is the first living enemy in ID order; with Space the nearest
// living enemy, equal distances to the smallest ID (总指挥 2026-12-01).
func (r *runState) target(u *unit) *unit {
	var best *unit
	var bestD int64
	for _, o := range r.units {
		if o.c.Side == u.c.Side || o.dead {
			continue
		}
		if r.sp == nil {
			return o
		}
		if d := geom.Dist2(u.pos, o.pos); best == nil || d < bestD { // strict: ties keep the smaller ID (units are in ID order)
			best, bestD = o, d
		}
	}
	return best
}

func (r *runState) ready(u *unit, c skill.Contract, t num.Millis) bool {
	if c.SkillID == "" || t < u.cooldowns[c.SkillID] || u.mp < c.Cost*mpScale {
		return false
	}
	tgt := r.target(u)
	for i, d := range u.c.Mechanics.Resources {
		for _, cr := range d.Consumes {
			if cr.Skill == c.SkillID && cr.Require && r.stacks(u, i, tgt) < max(cr.MinStacks, 1) {
				return false
			}
		}
	}
	return true
}

// held reports a skill the movement intent holds back (Space only).
func (r *runState) held(u *unit, id build.SkillID) bool {
	return r.sp != nil && slices.Contains(u.intent.HoldSkills, id)
}

// candidates lists the active skills in policy order.
func candidates(c *Combatant) []skill.Contract {
	all := allSkills(c)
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

// allSkills is the skill bar followed by the soul abilities, in a new slice.
func allSkills(c *Combatant) []skill.Contract {
	return append(slices.Clone(c.SkillBar), c.SoulAbilities...)
}

func (u *unit) casting(id build.SkillID) bool {
	return slices.ContainsFunc(u.casts, func(c *cast) bool { return c.c.SkillID == id })
}

// basicRecovery reports a unit whose only cast is its basic attack past the
// commit point: another skill may start and cut that recovery short
// (DEC-2026-150). Only one-cast-at-a-time policies ask.
func (u *unit) basicRecovery() bool {
	return len(u.casts) == 1 && u.casts[0].basic && u.casts[0].st.Committed
}

// choose starts casts. Normally one cast at a time: the first ready skill by
// policy, else the basic attack. With IgnoreWindupGaps (the static
// comparison mode) every ready skill and the basic attack start on their
// own with zero windup, so windups never delay anything. Nothing starts
// before the combatant's StartAt.
//
// With Space a skill starts only castable at the target (in range, in
// sight when it needs it), nothing starts while the movement intent holds
// casts, and a starting cast fixes its hit area (aimAt).
func (r *runState) choose(u *unit, t num.Millis) {
	tgt := r.target(u)
	if t < u.c.StartAt || tgt == nil || (r.sp != nil && u.intent.HoldCasts) {
		return
	}
	free := u.c.Policy.IgnoreWindupGaps
	recovering := u.basicRecovery()
	if !free && len(u.casts) > 0 && !recovering {
		return
	}
	for _, c := range u.cands {
		if (free && u.casting(c.SkillID)) || r.held(u, c.SkillID) || !r.ready(u, c, t) || !r.castable(u, c, tgt) {
			continue
		}
		if free {
			c.Windup, c.CommitAt = 0, 0 // the comparison mode ignores windups entirely
		}
		if recovering {
			u.casts = u.casts[:0] // the skill cuts the basic attack's recovery (DEC-2026-150)
		}
		r.start(u, &cast{c: c, st: skill.StartCast(c, t)}, t)
		if !free {
			return
		}
	}
	b := u.c.BasicAttack
	if b.SkillID == "" || t < u.basicReady || (!free && len(u.casts) > 0) || u.casting(b.SkillID) || !r.castable(u, b, tgt) {
		return
	}
	u.basicReady = t + skill.BasicInterval(r.p.Skill, b.Cooldown, num.BPS(stat(&u.snap, attr.StatAttackSpeed)), 0)
	r.start(u, &cast{c: b, st: skill.StartCast(b, t), basic: true}, t)
}

// start begins a cast.
func (r *runState) start(u *unit, cs *cast, t num.Millis) {
	u.casts = append(u.casts, cs)
	r.aimAt(u, cs)
	r.emit(Event{At: t, Kind: EventCast, Source: u.c.ID, Skill: cs.c.SkillID})
}

// commit spends the resource, starts the cooldown, applies self shields and
// queues the hits (Mechanics SkillMod.Hits splits the coefficient).
func (r *runState) commit(u *unit, cs *cast, t num.Millis) ([]pendingHit, error) {
	c := cs.c
	if !cs.basic {
		u.mp -= c.Cost * mpScale
		u.bd.ResourceSpent += c.Cost
		u.cooldowns[c.SkillID] = skill.CooldownEnd(r.p.Skill, c, num.BPS(stat(&u.snap, attr.StatCooldownReduction)), t)
	}
	u.commits[c.SkillID] = t
	r.emit(Event{At: t, Kind: EventCommit, Source: u.c.ID, Skill: c.SkillID})
	if c.SelfShield > 0 {
		if err := r.selfShield(u, c, t); err != nil {
			return nil, err
		}
	}
	if err := r.selfHeal(u, c, t); err != nil {
		return nil, err
	}
	if err := r.selfBuffs(u, c.SkillID, false, t); err != nil {
		return nil, err
	}
	targets := r.hitTargets(u, cs, t)
	if len(targets) == 0 || (c.Coefficient == 0 && c.FlatValue == 0 && len(c.ApplyEffectIDs) == 0 && !hasTargetBuffs(u.c, c.SkillID)) {
		return nil, nil
	}
	n := max(u.c.Mechanics.skillMod(c.SkillID).Hits, 1)
	part := c
	share, err := num.DivFloor(int64(c.Coefficient), int64(n)) // even split of a multi-hit skill
	if err != nil {
		return nil, err
	}
	part.Coefficient = num.RatioFP(share)
	shared := &castState{ownStacks: map[int]int{}}
	out := make([]pendingHit, 0, n*len(targets))
	for k, to := range targets {
		for range n {
			r.hitSeq++
			out = append(out, pendingHit{from: u, to: to, c: part, seq: r.hitSeq, ordinal: k, count: len(targets), cast: shared})
		}
	}
	return out, r.castShields(u, c.SkillID, len(targets), t)
}

// targets lists the living enemies a cast hits, in ID order from the first
// (05 §4.4 "几何命中"). A skill with max_targets above one, or an area shape
// (anything but SINGLE or NONE), hits up to max_targets enemies, every enemy
// when max_targets is empty; others hit the first enemy. The timeline has
// no positions: the scenario's enemies stand inside the area (a pack or a
// group fight bunched in range, 23 §11.1).
func (r *runState) targets(u *unit, c skill.Contract) []*unit {
	limit := 1
	if area(c.Shape) {
		limit = len(r.units)
		if c.MaxTargets > 0 {
			limit = c.MaxTargets
		}
	}
	if c.MaxTargets > 1 {
		limit = c.MaxTargets
	}
	var out []*unit
	for _, o := range r.units {
		if o.c.Side != u.c.Side && !o.dead {
			out = append(out, o)
			if len(out) == limit {
				break
			}
		}
	}
	return out
}

func area(shape string) bool {
	return shape != "" && shape != "SINGLE" && shape != "NONE"
}

// selfShield applies a skill's self shield (05 §6.2, §6.5).
func (r *runState) selfShield(u *unit, c skill.Contract, t num.Millis) error {
	pvp := r.pvp()
	var expires num.Millis // a contract without a duration keeps the shield until depleted
	if c.Duration > 0 {
		expires = t + c.Duration
	}
	res, st, err := combat.ResolveShield(r.p.Combat, combat.ShieldInput{
		Caster: u.snap, Target: u.snap, Scene: r.sc.Scene, MaxHPRatio: c.SelfShield,
		Kind: string(c.SkillID), ID: fmt.Sprintf("%s@%d", c.SkillID, t), ExpiresAt: expires,
		SelfCast: true, CasterInPVPCombat: pvp,
	}, combat.TargetState{HP: u.hp, Shields: u.shields})
	if err != nil {
		return err
	}
	u.shields = st.Shields
	r.emit(Event{At: t, Kind: EventShield, Source: u.c.ID, Target: u.c.ID, Skill: c.SkillID, Shield: res})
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
		b := u.bd
		b.Metrics = r.metrics(u)
		b.FinalPos = u.pos
		b.FinalHP, b.HPMax = u.hp, stat(&u.snap, attr.StatHPMax)
		out.Breakdown = append(out.Breakdown, b)
	}
	return out
}

func (r *runState) pvp() bool {
	return r.sc.Scene != combat.ScenePVE && r.sc.Scene != combat.SceneCave
}

// selfHeal applies a skill's heal on its caster (SkillMod.HealCoefficient and
// HealMaxHP; 05 §6.1, §6.4, §6.5): overheal yields no effective heal.
func (r *runState) selfHeal(u *unit, c skill.Contract, t num.Millis) error {
	sm := u.c.Mechanics.skillMod(c.SkillID)
	if sm.HealCoefficient == 0 && sm.HealMaxHP == 0 {
		return nil
	}
	hpMax := stat(&u.snap, attr.StatHPMax)
	base, err := sm.HealMaxHP.Apply(hpMax, num.Floor)
	if err != nil {
		return err
	}
	res, w, err := combat.ResolveHeal(r.p.Combat, combat.HealInput{
		Caster: u.snap, Target: u.snap, Scene: r.sc.Scene, Base: base, Coefficient: sm.HealCoefficient,
		Missing: hpMax - u.hp, SelfCast: true, At: t, CasterInPVPCombat: r.pvp(), TargetInPVPCombat: r.pvp(),
	}, u.recovery)
	if err != nil {
		return err
	}
	u.recovery = w
	u.hp += res.Effective
	u.bd.TotalHealing += res.Effective
	r.emit(Event{At: t, Kind: EventHeal, Source: u.c.ID, Target: u.c.ID, Skill: c.SkillID, Heal: res})
	return nil
}
