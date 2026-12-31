package cast

import (
	"fmt"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/hit"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// Config is the machine's build configuration.
type Config struct {
	// DebugUnlock allows GM debug unlocks at all; formal builds turn it
	// off and every debug unlock is ignored (DEC-2026-106①).
	DebugUnlock bool
}

// World is what the machine reads of the map (the scene implements it).
type World interface {
	Entity(id entity.ID) (*entity.Entity, bool)
	// TestRange reports a private test range instance (P1-A19).
	TestRange() bool
	// Stacks is the layers of owner's status on holder (P1-A11; the
	// mechanics' required resources read it). holder may be nil.
	Stacks(owner, holder *entity.Entity, status string) int
	// All lists the map's entities in ID order (hit candidates).
	All() []*entity.Entity
	// InSafeZone reports a point inside a safe zone, boundary included
	// (09 §3.1).
	InSafeZone(p geom.Pt) bool
	// SightBlocked reports whether a map blocker cuts the sight line a→b
	// (units never block; skills.line_of_sight).
	SightBlocked(a, b geom.Pt) bool
}

// Request is one SkillSubmit.
type Request struct {
	Seq       uint32
	Skill     build.SkillID
	Target    entity.ID
	Point     geom.Pt
	HasPoint  bool
	Facing    uint32
	HasFacing bool
	// Auto: the server starts this basic attack for the player's auto
	// attack (P1-S07); it carries no client sequence and moves none.
	Auto bool
}

// Outcome is what happened to a cast in one call.
type Outcome struct {
	// Commit: the commit point was crossed (resource spent, cooldown
	// started); the caller resolves the hits.
	Commit bool
	// End: the cast is over; Result says how.
	End    bool
	Result pb.CastOutcome
	// Reason is the interrupt reason (combat.skill.resolved).
	Reason string
	// Cast is the cast as it stood (valid after it ended).
	Cast entity.Casting
	// Dodged lists the targets that stood in the warning at the start and
	// left it by the commit point (combat.counter.performed, P1-A10).
	Dodged []entity.ID
	// RecastOpened: the commit opened a two-stage skill's second-stage
	// window (no cooldown yet; P2-F04). Returned: a second stage's commit
	// returned the caster to its recorded point.
	RecastOpened, Returned bool
}

// Machine runs the casts of one map.
type Machine struct {
	book  *Book
	cfg   Config
	root  uint64
	cands []hit.Cand // reused hit candidates
	picks []hit.Cand // reused selection
	// cut is the basic attack whose recovery the latest Submit cut short
	// (DEC-2026-150), until TakeCut.
	cut    Outcome
	hasCut bool
	// The tick's simultaneous displacements (PlanDashes, ISS-177): the
	// settled landings by caster, and reused scratch.
	plans   map[entity.ID]dashPlan
	dashes  []combat.Dash
	dashers []*entity.Entity
	stops   []entity.ID
	// rangeErrs counts forecast ranges rules rejected (shown as 0, 0).
	rangeErrs uint64
}

// New returns a machine over book.
func New(book *Book, cfg Config) *Machine { return &Machine{book: book, cfg: cfg} }

// Book is the machine's skill table.
func (m *Machine) Book() *Book { return m.book }

// Submit validates r and, when every check passes, starts the cast on e
// (e.Cast); it returns 0 or the SKILL_* (or WORLD_*) error code. A
// rejection changes nothing. Checks in order: caster alive, sequence,
// skill known, unlocked, equipped, action free, cooldown, resource,
// mechanic condition, target and range, line of sight (05 §4.4's first
// steps are A10's).
func (m *Machine) Submit(w World, e *entity.Entity, r Request, now num.Millis) pb.ErrorCode {
	switch {
	case !e.Alive:
		return pb.ErrorCode_ERROR_CODE_WORLD_ENTITY_DEAD
	case e.Kind == entity.Player && !r.Auto && r.Seq <= e.CastSeq:
		return pb.ErrorCode_ERROR_CODE_PROTOCOL_VIOLATION
	}
	en, ok := m.book.Entry(r.Skill)
	if !ok {
		return pb.ErrorCode_ERROR_CODE_SKILL_UNKNOWN
	}
	if code := m.usable(w, e, en); code != 0 {
		return code
	}
	if controlled(e, en) {
		return pb.ErrorCode_ERROR_CODE_SKILL_ACTION_LOCKED
	}
	cut := cutsRecovery(e, en)
	if (e.Cast.Active || e.Action != entity.ActionFree) && !cut {
		return pb.ErrorCode_ERROR_CODE_SKILL_ACTION_LOCKED
	}
	if code := m.ready(w, e, en, r, now); code != 0 {
		return code
	}
	inSafe := w.InSafeZone(e.Move.Pos())
	if inSafe && offensive(en) && !supportive(en) {
		return pb.ErrorCode_ERROR_CODE_SKILL_IN_SAFE_ZONE
	}
	tgt, code := m.aim(w, e, en, r)
	if code != 0 {
		return code
	}
	if code := sight(w, e, en.Contract, r, tgt); code != 0 {
		return code
	}
	if code := safeTarget(w, e, en, tgt, inSafe); code != 0 {
		return code
	}
	if g, ok := w.(Gate); ok {
		if code := g.Validate(e, en, r, tgt, m.root+1, now); code != 0 {
			return code
		}
	}
	if cut {
		m.cut = Outcome{End: true, Result: pb.CastOutcome_CAST_OUTCOME_COMMITTED}
		m.finish(e, &m.cut)
		m.hasCut = true
	}
	m.start(w, e, en, r, tgt, now)
	return 0
}

// controlled reports a control state forbidding e to use en (05 §7.0.1,
// P2-A02): hard control forbids every cast, silence the skills, disarm
// the basic attack. Root forbids only moving.
func controlled(e *entity.Entity, en *Entry) bool {
	cc := &e.Combat.CC
	return cc.Hard || cc.Silence && !en.Basic || cc.Disarm && en.Basic
}

// Gate is the optional last check of a submission, after every kernel
// check passed: the scene runs the skill behaviour's Validate there
// (P1-A17). root is the root event the cast will get; 0 or the error code.
type Gate interface {
	Validate(e *entity.Entity, en *Entry, r Request, target entity.ID, root uint64, now num.Millis) pb.ErrorCode
}

// usable checks ownership, unlock and the bar.
func (m *Machine) usable(w World, e *entity.Entity, en *Entry) pb.ErrorCode {
	if e.Kind != entity.Player {
		if en.Contract.Owner != e.Template {
			return pb.ErrorCode_ERROR_CODE_SKILL_NOT_UNLOCKED
		}
		return 0
	}
	id := en.Contract.SkillID
	if !m.Unlocked(w, e, id) {
		return pb.ErrorCode_ERROR_CODE_SKILL_NOT_UNLOCKED
	}
	if !en.Basic && !contains(m.Bar(e), id) {
		return pb.ErrorCode_ERROR_CODE_SKILL_NOT_EQUIPPED
	}
	return 0
}

// ready checks the cooldown, the resource and the mechanics' required
// resources (timeline.Mechanics ConsumeRule.Require, as the kernel does).
func (m *Machine) ready(w World, e *entity.Entity, en *Entry, r Request, now num.Millis) pb.ErrorCode {
	k := en.Contract
	if e.Kind != entity.Player && now < e.BasicReady {
		return pb.ErrorCode_ERROR_CODE_SKILL_ON_COOLDOWN // the monster attack interval (10 §2)
	}
	if en.Basic {
		if now < e.BasicReady {
			return pb.ErrorCode_ERROR_CODE_SKILL_ON_COOLDOWN
		}
	} else if cd, ok := e.Combat.CooldownOf(string(k.SkillID)); ok && !skill.CooldownReady(cd.ReadyAt, now) {
		return pb.ErrorCode_ERROR_CODE_SKILL_ON_COOLDOWN
	}
	stage2, lapsed := recastState(e, en, now)
	if lapsed {
		return pb.ErrorCode_ERROR_CODE_SKILL_ON_COOLDOWN // the window ended: its cooldown starts this tick
	}
	if !en.Basic && !stage2 && e.Combat.MP < k.Cost {
		return pb.ErrorCode_ERROR_CODE_SKILL_INSUFFICIENT_RESOURCE
	}
	var tgt *entity.Entity
	if r.Target != 0 {
		tgt, _ = w.Entity(r.Target)
	}
	mech := m.book.Mechanics(m.Manual(e), e.Skills.Node)
	for _, d := range mech.Resources {
		holder := e
		if d.OnTarget {
			holder = tgt
		}
		for _, cr := range d.Consumes {
			if cr.Skill == k.SkillID && cr.Require && w.Stacks(e, holder, d.Status) < max(cr.MinStacks, 1) {
				return pb.ErrorCode_ERROR_CODE_SKILL_CONDITION_UNMET
			}
		}
	}
	return 0
}

// aim checks the target rule and the range: a targeted skill needs a
// living other entity within range_m; a ground skill a point within it.
// A range of 0 (not configured, ISS-101) is not checked.
func (m *Machine) aim(w World, e *entity.Entity, en *Entry, r Request) (entity.ID, pb.ErrorCode) {
	k := en.Contract
	switch aimKinds[k.TargetRule] {
	case pb.SkillAimKind_SKILL_AIM_KIND_TARGET:
		if AimsAlly(k.TargetRule) {
			return aimAlly(w, e, k, r.Target)
		}
		t, ok := w.Entity(r.Target)
		if !ok || !hit.Hostile(e, t) || w.InSafeZone(t.Move.Pos()) {
			return 0, pb.ErrorCode_ERROR_CODE_SKILL_INVALID_TARGET
		}
		if !within(e.Move.Pos(), t.Move.Pos(), k.Range) {
			return 0, pb.ErrorCode_ERROR_CODE_SKILL_OUT_OF_RANGE
		}
		return t.ID, 0
	case pb.SkillAimKind_SKILL_AIM_KIND_GROUND:
		if !r.HasPoint {
			return 0, pb.ErrorCode_ERROR_CODE_SKILL_INVALID_TARGET
		}
		if !within(e.Move.Pos(), r.Point, k.Range) {
			return 0, pb.ErrorCode_ERROR_CODE_SKILL_OUT_OF_RANGE
		}
	}
	return 0, 0
}

// aimAlly checks an ally-target skill's target (ISS-352): a living
// friendly entity (hit.Friendly) within range_m; ALLY excludes the caster,
// ALLY_OR_SELF takes it, also as target 0. It returns the resolved target.
func aimAlly(w World, e *entity.Entity, k skill.Contract, target entity.ID) (entity.ID, pb.ErrorCode) {
	self := k.TargetRule == ruleAllyOrSelf
	if target == 0 && self {
		target = e.ID
	}
	t, ok := w.Entity(target)
	if !ok || !t.Alive || !hit.Friendly(e, t) || t.ID == e.ID && !self {
		return 0, pb.ErrorCode_ERROR_CODE_SKILL_INVALID_TARGET
	}
	if !within(e.Move.Pos(), t.Move.Pos(), k.Range) {
		return 0, pb.ErrorCode_ERROR_CODE_SKILL_OUT_OF_RANGE
	}
	return t.ID, 0
}

// offensive reports a skill that reaches others: a hit area or a target.
// Players inside a safe zone cannot cast those out of it (09 §3.1).
func offensive(en *Entry) bool {
	return en.Contract.Shape != "NONE" || aimKinds[en.Contract.TargetRule] == pb.SkillAimKind_SKILL_AIM_KIND_TARGET
}

// within reports a distance of at most rng (0 = not limited); the edge
// counts as inside.
func within(a, b geom.Pt, rng num.Millimetres) bool {
	if rng <= 0 {
		return true
	}
	dx, dy := a.X-b.X, a.Y-b.Y
	return dx*dx+dy*dy <= int64(rng)*int64(rng)
}

func (m *Machine) start(w World, e *entity.Entity, en *Entry, r Request, tgt entity.ID, now num.Millis) {
	k := en.Contract
	m.root++
	facing := e.Move.Facing()
	if r.HasFacing {
		facing = r.Facing
	}
	var target *entity.Entity
	if tgt != 0 {
		target, _ = w.Entity(tgt)
	}
	e.Cast = entity.Casting{Active: true, Basic: en.Basic, Skill: k.SkillID, Seq: r.Seq, Root: m.root,
		State: skill.StartCast(k, now), Contract: k, Target: tgt, Point: r.Point, Facing: facing,
		Interruptible: k.Interruptible && !e.Combat.CC.TakeInterruptGuard(k.SkillID), Heavy: en.HeavyCast, Anim: en.Anim, TestMarked: m.testMarked(w, e)}
	// A displacement skill's warning is drawn at its predicted landing
	// (DEC-2026-140②).
	origin := e.Move.Pos()
	if land, ok := m.landing(w, e, &e.Cast, false); ok {
		origin, e.Cast.Dash, e.Cast.Landing = land, true, land
	}
	warn := hit.Warning(k, en.Telegraph, origin, facing, target, r.Point, aimKinds[k.TargetRule])
	e.Cast.Warning = warn
	if warn == nil {
		e.Cast.Marker = hit.Marker(k, en.Telegraph, en.SelfRadius, origin, facing)
	}
	if warn != nil && k.CommitAt > 0 {
		for _, c := range m.inside(w, e, warn, 0) {
			e.Cast.Watch(c.ID)
		}
	}
	if e.Kind == entity.Player && !r.Auto {
		e.CastSeq = r.Seq
	}
	startStage2(e, en, now)
	if e.Kind != entity.Player && e.Combat.Interval > 0 {
		// A monster strikes once per attack interval of its rank (10 §2;
		// its skills carry cooldown 0, ISS-148).
		e.BasicReady = now + e.Combat.Interval
	}
	if en.Basic {
		e.BasicReady = now + m.BasicInterval(e, k)
	}
	// An instant cast (no windup, no recovery) ends in this tick's timeline
	// phase and does not stop the caster's movement.
	if k.CommitAt+k.Recovery > 0 {
		e.Action = entity.ActionCasting
	}
}

// testMarked: the cast relies on an open debug unlock or runs in a test
// range (DEC-2026-106①, TR-32).
func (m *Machine) testMarked(w World, e *entity.Entity) bool {
	return w.TestRange() || m.DebugActive(w, e)
}

// Step advances e's cast to now with skill.StepCast: at the commit point it
// spends the cost and records the cooldown end (05 §10.4).
func (m *Machine) Step(w World, e *entity.Entity, now num.Millis) Outcome {
	if !e.Cast.Active {
		return Outcome{}
	}
	c := &e.Cast
	st := skill.StepCast(c.Contract, c.State, now)
	c.State = st.State
	out := Outcome{Commit: st.Commit}
	if st.Commit && !c.Basic {
		en, _ := m.book.Entry(c.Skill)
		out.RecastOpened = m.commitSpend(e, en, c.CommitAt())
	}
	if st.Commit {
		m.dashCommit(w, e) // displacement first, then the targets (DEC-2026-140②)
		out.Returned = m.returnCommit(w, e)
		out.Dodged = m.commitHits(w, e)
	}
	if st.Done {
		out.End, out.Result = true, pb.CastOutcome_CAST_OUTCOME_COMMITTED
		m.finish(e, &out)
	} else {
		out.Cast = *c
	}
	return out
}

func (m *Machine) finish(e *entity.Entity, out *Outcome) {
	out.Cast = e.Cast
	e.Cast = entity.Casting{}
	if e.Action == entity.ActionCasting {
		e.Action = entity.ActionFree
	}
}

// Cancel cancels e's cast seq during its windup by the skill's
// cancel_rule; nothing is spent. After the commit point, for another
// sequence or under cancel_rule NONE it returns SKILL_NOT_CANCELLABLE.
func (m *Machine) Cancel(e *entity.Entity, seq uint32, now num.Millis) (Outcome, pb.ErrorCode) {
	c := &e.Cast
	if !c.Active || c.Seq != seq || c.State.Committed {
		return Outcome{}, pb.ErrorCode_ERROR_CODE_SKILL_NOT_CANCELLABLE
	}
	if en, ok := m.book.Entry(c.Skill); !ok || en.Cancel != CancelBeforeCommit {
		return Outcome{}, pb.ErrorCode_ERROR_CODE_SKILL_NOT_CANCELLABLE
	}
	out := Outcome{End: true, Result: pb.CastOutcome_CAST_OUTCOME_CANCELLED}
	m.finish(e, &out)
	return out, 0
}

// Interrupt judges an interrupt event of power against e's cast
// (combat.Interrupt, 05 §7.0): an interrupted windup does not resolve,
// spends the interrupt share of its cost and enters the interrupt share of
// its base cooldown (timeline.Mechanics InterruptRule overrides the
// default ratios). The cast ends, so a later event finds nothing.
func (m *Machine) Interrupt(e *entity.Entity, power int, now num.Millis) (Outcome, error) {
	c := &e.Cast
	if !c.Active || c.Basic {
		return Outcome{}, nil
	}
	k := c.Contract
	phase := combat.PhaseWindup
	if c.State.Committed {
		phase = combat.PhaseCommitted
	}
	in := combat.InterruptInput{Phase: phase, Interruptible: c.Interruptible, InterruptImmune: k.InterruptImmune,
		CastStability: k.CastStability, Boss: e.Profile.Boss(), Power: power, Cost: k.Cost, BaseCooldown: k.Cooldown}
	for _, o := range m.book.Mechanics(m.Manual(e), e.Skills.Node).Interrupts {
		if o.Skill == k.SkillID {
			in.OverrideOnInterrupt, in.MPCostRatio, in.CooldownRatio = true, o.MPCost, o.Cooldown
		}
	}
	ir, err := combat.Interrupt(m.book.combat, in)
	if err != nil {
		return Outcome{}, fmt.Errorf("cast: interrupt %s: %w", k.SkillID, err)
	}
	if !ir.Interrupted {
		return Outcome{}, nil
	}
	if !c.Stage2 { // a second stage spent nothing; its cooldown already runs (P2-F04)
		e.Combat.MP = max(e.Combat.MP-ir.MPCost, 0)
		e.Combat.SetCooldown(entity.Cooldown{Skill: string(k.SkillID), ReadyAt: now + ir.Cooldown, Total: ir.Cooldown})
	}
	if en, ok := m.book.Entry(k.SkillID); ok && en.InterruptGuard {
		e.Combat.CC.GuardInterrupt(k.SkillID)
	}
	out := Outcome{End: true, Result: pb.CastOutcome_CAST_OUTCOME_INTERRUPTED, Reason: ir.Reason}
	m.finish(e, &out)
	return out, nil
}

// Abort ends e's cast without effect (death, leaving the map) and reports
// whether there was one.
func (m *Machine) Abort(e *entity.Entity) (Outcome, bool) {
	if !e.Cast.Active {
		return Outcome{}, false
	}
	out := Outcome{End: true, Result: pb.CastOutcome_CAST_OUTCOME_ABORTED}
	m.finish(e, &out)
	return out, true
}

func stat(e *entity.Entity, id attr.StatID) int64 {
	v, _ := e.Stats.Get(id)
	return v
}

func contains(s []build.SkillID, id build.SkillID) bool {
	for _, x := range s {
		if x == id {
			return true
		}
	}
	return false
}
