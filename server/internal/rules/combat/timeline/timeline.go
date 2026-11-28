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

// Policy decides what a combatant casts.
type Policy struct {
	Kind             PolicyKind
	Priority         []build.SkillID
	IgnoreWindupGaps bool // "no windup gap" comparison mode (P0-A14)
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
