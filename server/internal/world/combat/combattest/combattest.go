// Package combattest is the headless combat fixture (P1-S06 interface,
// P1-A18 implementation; docs/architecture/test-range.md §2, §4). It runs
// the real combat kernel and formula library without a database, Redis or
// network, so `go test ./internal/content/...` works offline. Content tests
// may import it (shj-check imports allows _test.go files under content).
//
// A skill test is meant to fit in about 15 lines:
//
//	f := combattest.New(t, combattest.Options{Registry: reg})
//	me := f.Caster(combattest.CasterSpec{Class: "qmj", Node: 3, Skills: []api.SkillID{"qmj_s1"}})
//	dummy := f.Dummy(combattest.DummySpec{At: api.Vec2{X: 2000}})
//	f.Cast(me, "qmj_s1", combattest.Aim{Target: dummy})
//	f.Advance(650)
//	f.AssertFormula(f.Hits()[0])
//
// The scene is built like a live map's (cast machine, resolver, combat
// state, effect container, the registry's modules, monster AI) on a flat
// test-range arena from the formal data/config, so the swordsman's skills
// run with their real rows. Time starts at 0; a Cast takes effect at the
// current time and Advance runs every tick due, in the loop's phase order.
//
// Every method fails the test (tb.Fatalf) on fixture errors instead of
// returning them, so tests stay short.
package combattest

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// Options configure a fixture.
type Options struct {
	// Registry holds the content modules under test; nil means generic
	// behaviour only.
	Registry *api.Registry
	// ConfigDir is the configuration root; empty means the repository's
	// data/config.
	ConfigDir string
	// Seed fixes RNG_COMBAT for the run (TR-21).
	Seed uint64
	// Behaviors sets skills.behavior_id on top of the configuration, for
	// trying a module before its key is in data/config (P1-A18).
	Behaviors map[api.SkillID]api.BehaviorID
	// Terrain puts walls and unstandable areas on the flat arena (SEC-003
	// in content tests); nil keeps every point standable and no wall.
	Terrain *Terrain
	// Effects are extra skill/effects rows on top of the configuration
	// (test trigger sources and their marks, P2-A05).
	Effects []map[string]any
}

// Terrain is the fixture's optional ground: Walls are polygons (vertices
// in either winding) that block every segment touching them and every
// point inside or on them; NoStand are polygons whose inside and boundary
// are not standable but that segments may cross. Moves, displacements,
// line of sight and projectiles read it like a map's edge table; monster
// paths in the fixture stay straight lines.
type Terrain struct {
	Walls   [][]api.Vec2
	NoStand [][]api.Vec2
}

// CasterSpec builds a player caster. Band applies a standard build
// (G0–G3); fields left empty take the class defaults.
type CasterSpec struct {
	Class  string // classes.id
	Node   build.Node
	Manual string // manuals.id
	Band   build.Band
	Skills []api.SkillID // extra skills placed on the bar, unlock rules ignored
	At     api.Vec2
	Facing api.Facing
}

// DummySpec builds a training dummy (TR-02).
type DummySpec struct {
	HPMax      int64 // 0: configured default
	Defense    int64
	FightsBack bool
	Moves      bool
	At         api.Vec2
}

// Aim is a cast's target: an entity, a ground point or a direction.
type Aim struct {
	Target api.EntityID
	Point  api.Vec2
	Facing api.Facing
}

// Hit is one settled damage in the fixture's log.
type Hit struct {
	At     num.Millis
	Source api.EntityID
	Ref    api.SettleRef
	Report api.DamageReport
	// idx is the hit's place in the fixture's log (its recorded inputs).
	idx int
}

// Fire is one trigger fire the kernel recorded on a holder (a counting
// source's calls that did not pay off are not fires).
type Fire struct {
	Effect api.EffectID
	Target api.EntityID
	Root   uint64
	At     num.Millis
}

// TriggerSource is a registered trigger source: its timing, condition
// and the interval between fires across root events (declared, or
// trigger.default_icd_ms); Self and Counting are its trigger.acts_on SELF
// and trigger.counting (ISS-379, ISS-380).
type TriggerSource struct {
	Event, Condition string
	Interval         num.Millis
	Declared         bool
	Self, Counting   bool
}

// Event is one entry of the fixture's event stream, in kernel order.
type Event struct {
	At    num.Millis
	Event api.Event
}

// Fixture is a combat scene under test.
type Fixture interface {
	// Scene.
	Caster(spec CasterSpec) api.EntityID
	Dummy(spec DummySpec) api.EntityID
	Monster(templateID string, at api.Vec2) api.EntityID

	// Actions and time.
	Cast(caster api.EntityID, skill api.SkillID, aim Aim)
	Move(e api.EntityID, to api.Vec2)
	Advance(d num.Millis)
	Now() num.Millis

	// Observations.
	HP(e api.EntityID) int64
	// SetHP sets e's current HP within 1 and its max HP (wounding a target
	// for heal and shield tests).
	SetHP(e api.EntityID, hp int64)
	// Shield is the remaining total of e's shields (05 §6.2).
	Shield(e api.EntityID) int64
	MP(e api.EntityID) int64
	Position(e api.EntityID) api.Vec2
	Stacks(e api.EntityID, s api.StatusID) int
	CooldownEnd(e api.EntityID, skill api.SkillID) num.Millis
	// Stat is e's current combat panel value of stat (0 for an unknown
	// stat): attribute sources of effects show here after the movement
	// phase that recomputes the panel.
	Stat(e api.EntityID, stat attr.StatID) int64
	Hits() []Hit
	Events() []Event
	// Fires are the kernel's recent trigger fire records of holder's
	// effects (05 §8.1: once per target and root, interval): what each
	// trigger source fired on, under which root event, when.
	Fires(holder api.EntityID) []Fire
	// TriggerSource is the kernel's registered trigger source of effects
	// row effect (P2-A05).
	TriggerSource(effect api.EffectID) (TriggerSource, bool)
	// DerivedDropped counts derived settlements the per-character rate
	// cap dropped.
	DerivedDropped() uint64
	// ApplyEffect applies effects row effect from src to tgt outside a
	// cast (the test range's tool).
	ApplyEffect(src, tgt api.EntityID, effect api.EffectID)

	// Assertions.
	// AssertFormula checks a hit against the formula library recomputed
	// from the same inputs ("等于公式库的结果", test-range.md §4).
	AssertFormula(h Hit)
	AssertStacks(e api.EntityID, s api.StatusID, want int)
	AssertPosition(e api.EntityID, want api.Vec2, tolerance num.Millimetres)
	// AssertEverySkillHits is the dummy comparison's alarm (DEC-2026-143):
	// every skill a caster cast in this fixture must have settled at least
	// one hit; except names the skills whose misses the test scenario makes
	// legal (an empty dash path, a target out of reach).
	AssertEverySkillHits(except ...api.SkillID)
	// RunCase executes a saved test-range case file (P0-S08 format) and
	// checks its expectations.
	RunCase(path string)
}

// New returns a fixture on the configuration of opts.ConfigDir (loaded
// once per directory and process). It needs no database, Redis or
// network.
func New(tb testing.TB, opts Options) Fixture {
	tb.Helper()
	return newFixture(tb, opts, false)
}

// newLoop is a fixture whose scene a real zone.Zone drives on a fake clock
// (casts are posted and run at the next tick): the fixture-versus-loop
// equivalence test uses it.
func newLoop(tb testing.TB, opts Options) Fixture {
	tb.Helper()
	return newFixture(tb, opts, true)
}
