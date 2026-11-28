// Package loot resolves monster deaths: draw counts, base yields, grade
// pools, luck, templates, set and unique replacement, soul drops and source
// reachability (02_requirements/10 §8–§11).
//
// Owner: A line (docs/tasks/README.md §2). P0-S04 fixes the signatures;
// P0-A09–A11 implement them.
//
// # Generation handoff (DEC-2026-040)
//
// Order: eligibility → count and success → slot, base template, item level →
// grade → set or unique replacement → aptitude → budget → affixes → recheck.
// loot owns everything through the replacement. Count, success, slot,
// template, level and replacement draw on RNG_LOOT; the grade (pool
// filtering and luck included) draws on RNG_GEN step item.GenStepGrade (or
// soul.GenStepGrade) of the generation event. loot returns the filled
// item.GenerateRequest and soul.GenerateRequest values; the caller passes
// them to item.Generate and soul.Generate.
//
// Import direction: loot → item, soul (request types and step constants
// only). item and soul never import loot, so there is no cycle.
package loot

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/soul"
)

// Tier is a monster rank (monster_templates.rank).
type Tier string

// DeathEvent is the frozen death snapshot (02_requirements/10 §8 step 1).
type DeathEvent struct {
	EventID    uint64 // death event ID; seeds RNG_LOOT, reused on retry
	MonsterID  string
	Tier       Tier
	Node       build.Node // monster node; realm multiplier reads it, not the killer's
	Region     string
	MapID      string
	Eligible   int   // eligible participants (shared pools do not grow with it)
	Luck       int64 // killer's luck value
	AutoBattle bool
	// EssenceEligible: the death happened in a qualifying cave, so cave
	// essence is rolled (02_requirements/11 §4).
	EssenceEligible bool
	// CaveTier is the cave grade (HUANG, XUAN, DI, TIAN) of the death's
	// map; empty in the field. Units inside a cave read the cave's pool.
	CaveTier string
	// FieldEvent: a public field event (region event, field version of a
	// raid boss); it may yield rare species and natural souls.
	FieldEvent bool
	// GenEventIDs are pre-allocated instance-generation event IDs, consumed
	// in roll order and stored with the snapshot so retries reuse them.
	GenEventIDs []uint64
}

// MaterialGrant is a material quantity from a death.
type MaterialGrant struct {
	Material build.MaterialID
	Qty      int64
	Binding  bool
}

// Roll is one weighted draw; it fills loot.roll.started (death_event_id,
// pool_id, eligible_rule, luck_value) and loot.roll.resolved
// (filtered_pool_hash, roll_value, result_template, quality).
type Roll struct {
	PoolID           string
	Ordinal          int
	EligibleRule     string
	LuckValue        int64
	FilteredPoolHash string
	RollValue        uint64
	ResultTemplate   build.TemplateID
	Quality          build.Grade
	Path             []contract.RollStep // roll_path: stream and draw of each step
}

// DeathResult is everything a death yields.
type DeathResult struct {
	FormulaVersion string
	DeathEventID   uint64
	SpiritStone    int64
	Cultivation    int64
	Materials      []MaterialGrant
	Essence        int64 // cave essence (灵粹)
	Equipment      []item.GenerateRequest
	Souls          []soul.GenerateRequest
	Rolls          []Roll
}

// SourceRoute lists the legal sources of one template, set, unique and grade
// (P0-A11).
type SourceRoute struct {
	Kind     string // RouteEquipment or RouteSoul
	Template build.TemplateID
	SetID    build.SetID
	UniqueID build.UniqueID
	Grade    build.Grade
	Species  build.SpeciesID // soul routes
	Sources  []string        // monster IDs that can yield it
	Origins  []RouteOrigin   // every monster and node that can yield it
}
