// Package timeline is the deterministic combat timeline kernel: event queue,
// casting, resources, sect mechanics, soul abilities, triggers and metric
// extraction (02_requirements/05 §14; 02_requirements/23 §4).
//
// Owner: A line (docs/tasks/README.md §2; delivery path fixed by P0-A13).
// P0-S04 fixes the input and output types so that the inputs and outputs
// listed in 02_requirements/05 §14 each have a field; P0-A13–A15 implement
// Run and Metrics.
package timeline

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// PolicyKind selects a fixed casting policy (P0-A13).
type PolicyKind string

// Policies.
const (
	PolicyPriority   PolicyKind = "priority"    // cast the first ready skill in priority order
	PolicyFullRhythm PolicyKind = "full_rhythm" // cast every skill on cooldown
)

// Policy decides what a combatant casts and, in a scenario with Space, how
// it moves.
type Policy struct {
	Kind             PolicyKind
	Priority         []build.SkillID
	IgnoreWindupGaps bool // "no windup gap" comparison mode (P0-A14)
	// Move gives the combatant's movement intent each step it is free to
	// act (alive, not hard-controlled); nil approaches the target until the
	// next skill the policy wants is in range (P1-A21). Only read with
	// Space; the P0 fixed policies leave it nil.
	Move func(View) MoveIntent
}

// Combatant is one side's full input (02_requirements/05 §14: full panel,
// equipment instances, manual, souls, skill bar).
type Combatant struct {
	ID            string
	Side          int
	Loadout       build.Loadout // node, class, manual, equipment and soul instances, bar
	Panel         attr.Panel    // combat-layer panel
	Anchors       attr.NodeAnchors
	BasicAttack   skill.Contract
	SkillBar      []skill.Contract
	SoulAbilities []skill.Contract // from soul.AbilityContract
	Triggers      []combat.Trigger // sets, uniques, passives, mutations
	Policy        Policy
	Mechanics     Mechanics // sect mechanics, effects of triggers (P0-A14)
	// Snapshot, when set, replaces Panel's values: its conditional sources
	// are folded with the scenario's conditions (attr.ApplyConditions), so
	// scene-conditional affixes count only where they hold (BG-05).
	Snapshot *attr.Snapshot
	// Undying keeps the combatant in the fight at any HP: it never dies, so
	// a run measures the one-way kill time of its side on the other
	// (02_requirements/04 §3.1 "A→B"; DEC-2026-098 on DEC-2026-012).
	Undying bool
	// StartAt delays the combatant's first cast: it starts nothing before
	// this time (a multiple of the step; 0 = from the start). Harnesses use
	// it to spread a dummy's swing phase over seeds (DEC-2026-103).
	StartAt num.Millis
	// Pos and Facing place the combatant in a scenario with Space (integer
	// millimetres; facing in millidegrees, 0 = +x, counter-clockwise, as
	// rules/combat.Shape). Nil Pos takes the scenario's opening line
	// (Space.Start). The move speed is the panel's (attr.EffectiveMoveSpeed).
	Pos    *geom.Pt
	Facing uint32
}

// ScenarioKind names a scenario shape, e.g. single dummy, pack, duel; the
// scenario table (02_requirements/23 §11.1) defines the values.
type ScenarioKind string

// Scenario is the run setup (02_requirements/05 §14: scene, distance,
// latency, time limit, seed, rule version, config hash).
type Scenario struct {
	Kind        ScenarioKind
	Scene       combat.SceneType
	Distance    num.Millimetres
	TimeLimit   num.Millis
	Seed        uint64
	Latency     num.Millis
	TargetCount int
	RuleVersion string
	ConfigHash  string
	// AssumeTarget lists target statuses (status dictionary IDs of
	// on-target Mechanics resources) treated as always present at max
	// stacks and never consumed (02_requirements/04 §9.1: "目标始终带破绽、
	// 兽印或处于毒雾内").
	AssumeTarget []string
	// Conditions hold for every combatant in this scenario (scene tags).
	Conditions []attr.ConditionTag
	// Space gives the combatants positions, movement and terrain (P1-A21).
	// Nil is the P0 kernel: no positions, everyone in range of everything
	// (the near start), distance bands read Distance; its results are
	// unchanged by the position work, byte for byte.
	Space *Space
}

// Space is the positional setup of a scenario (P1-A21; 02_requirements/04
// §10.3: near and far starts; open, obstacle and objective terrain). It is
// the scenario's own simplified geometry, not a baked map (rules never
// depend on world). Coordinates are integer millimetres.
type Space struct {
	// Start is the opening distance between the two sides (side 0 on
	// x = −Start/2, side 1 on x = +Start/2, facing each other); the
	// matrix default is COMBAT-MATRIX-V1 duels.far_start_m (DEC-2026-106⑦).
	Start num.Millimetres
	// Bounds is the field (zero: unbounded); centres stay inside it less
	// a body radius.
	Bounds Box
	// Obstacles block walking, displacement, line of sight and projectiles.
	Obstacles []Box
	// Objective is the circle the objective terrain scores presence in
	// (Radius 0: none); Breakdown.ObjectiveTime reports it.
	Objective Circle
	// BodyRadius is every combatant's body radius (WORLD-RUNTIME-V1
	// world_runtime.body_radius_m, ISS-169): obstacles are inflated by it
	// for walking, and a dash stops one body radius in front of an enemy
	// (DEC-2026-141①).
	BodyRadius num.Millimetres
}

// Box is an axis-aligned rectangle [Min, Max].
type Box struct{ Min, Max geom.Pt }

// Circle is a circle of Centre and Radius (boundary inside).
type Circle struct {
	Centre geom.Pt
	Radius num.Millimetres
}

// MoveKind is a movement intent (P1-A21: 接近、远离、绕行、停步).
type MoveKind string

// Movement intents.
const (
	MoveApproach MoveKind = "approach" // walk toward Target (around obstacles) until within Range and in sight
	MoveRetreat  MoveKind = "retreat"  // walk straight away from Target
	MoveCircle   MoveKind = "circle"   // strafe around Target (Clockwise picks the way)
	MoveTo       MoveKind = "to"       // walk to Point (around obstacles)
	MoveStop     MoveKind = "stop"     // stand still
)

// MoveIntent is what a combatant wants to do with its feet this step.
// Target is a combatant ID (empty: the current target); Range is the
// distance Approach stops at, once the target is also in sight (0: the
// next wanted skill's cast distance; that 0 too: any distance). HoldCasts
// keeps the combatant from starting a cast this step (kiting); HoldSkills
// keeps only the listed skills from starting (saving an interrupt; P2-F01,
// ISS-182) while the others cast as usual.
type MoveIntent struct {
	Kind       MoveKind
	Target     string
	Point      geom.Pt
	Range      num.Millimetres
	Clockwise  bool
	HoldCasts  bool
	HoldSkills []build.SkillID
}

// View is what a movement policy sees at the start of a step.
type View struct {
	At     num.Millis
	Self   UnitView
	Target UnitView // the current target (zero when none)
	Units  []UnitView
	Space  *Space
	// Ready is when each of Self's cast skills is off cooldown again
	// (absolute; absent: never cast). Only Self's own cooldowns are shown.
	// The kernel reuses the map: it is valid during the policy call only
	// and editing it changes nothing (P2-F01, ISS-182).
	Ready map[build.SkillID]num.Millis
}

// CooldownLeft is the rest of Self's cooldown of id at the view's time (0:
// ready, or never cast).
func (v View) CooldownLeft(id build.SkillID) num.Millis {
	return max(v.Ready[id]-v.At, 0)
}

// UnitView is one combatant as a policy sees it.
type UnitView struct {
	ID        string
	Side      int
	Pos       geom.Pt
	HP, HPMax int64
	Casting   build.SkillID // the cast in progress, if any
	Committed bool          // that cast is past its commit point
	Dead      bool
}

// EventKind classifies a log entry.
type EventKind string

// Event is one entry of the event log: time, source, target, skill and the
// intermediate values of each step.
type Event struct {
	At      num.Millis
	Seq     uint64
	Kind    EventKind
	Source  string
	Target  string
	Skill   build.SkillID
	Hit     combat.HitResult
	Damage  combat.DamageApplied
	Heal    combat.HealResult
	Shield  combat.ShieldResult
	Control combat.ControlResult
	Note    string // e.g. dropped derived trigger, interrupt reason
	// Pos and To are positions of movement events (Space only): EventMove
	// at Pos with the intent in Note; EventDisplace from Pos to To.
	Pos, To geom.Pt
}

// EndReason says why a run ended.
type EndReason string

// End reasons.
const (
	EndKill    EndReason = "kill"
	EndTimeout EndReason = "timeout"
)

// Breakdown is one combatant's itemised output (02_requirements/05 §14:
// damage sources, DPS/HPS/EHP, resources, control coverage, 3 s peak).
type Breakdown struct {
	CombatantID    string
	DamageBySource map[string]int64
	TotalDamage    int64
	TotalHealing   int64
	ResourceSpent  int64
	ControlApplied num.Millis
	Metrics        build.MetricSet
	// Space only: distance walked and displaced, time spent alive in the
	// objective circle, and where the combatant stood at the end.
	Travel        num.Millimetres
	ObjectiveTime num.Millis
	FinalPos      geom.Pt
	// FinalHP and HPMax are the combatant's HP and maximum HP at the end
	// (the winner's remaining HP of CBT-B05's continuous metric, ISS-182).
	FinalHP, HPMax int64
}

// Result is one run's output (02_requirements/05 §14: event log, breakdown,
// TTK, timeout, winner, replay ID).
type Result struct {
	RuleVersion string
	ConfigHash  string
	Seed        uint64
	Events      []Event
	Breakdown   []Breakdown
	EndReason   EndReason
	Duration    num.Millis // TTK when EndReason is kill
	WinnerSide  int        // -1 when none
	ReplayID    string
}

// Percentiles summarise a distribution (02_requirements/05 §14).
type Percentiles struct {
	P10, P50, P90, P99 num.Millis
}

// Batch aggregates many seeds of one scenario.
type Batch struct {
	Runs            []Result
	Duration        Percentiles
	FailedReplayIDs []string
}
