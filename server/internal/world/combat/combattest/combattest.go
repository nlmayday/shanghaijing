// Package combattest is the headless combat fixture (P1-S06 interface,
// P1-A18 implementation; docs/architecture/test-range.md §2, §4). It runs
// the real combat kernel and formula library without a database, Redis or
// network, so `go test ./internal/content/...` works offline. Content tests
// may import it (shj-check imports allows _test.go files under content).
//
// A skill test is meant to fit in about 15 lines:
//
//	f := combattest.New(t, combattest.Options{Registry: reg})
//	me := f.Caster(combattest.CasterSpec{Class: "qingming", Manual: "qm_sha"})
//	dummy := f.Dummy(combattest.DummySpec{At: api.Vec2{X: 3000}})
//	f.Cast(me, "qm_duanyue", combattest.Aim{Target: dummy})
//	f.Advance(650)
//	f.AssertFormula(f.Hits()[0])
//
// Every method fails the test (tb.Fatalf) on fixture errors instead of
// returning them, so tests stay short.
package combattest

import (
	"testing"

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
	MP(e api.EntityID) int64
	Position(e api.EntityID) api.Vec2
	Stacks(e api.EntityID, s api.StatusID) int
	CooldownEnd(e api.EntityID, skill api.SkillID) num.Millis
	Hits() []Hit
	Events() []Event

	// Assertions.
	// AssertFormula checks a hit against the formula library recomputed
	// from the same inputs ("等于公式库的结果", test-range.md §4).
	AssertFormula(h Hit)
	AssertStacks(e api.EntityID, s api.StatusID, want int)
	AssertPosition(e api.EntityID, want api.Vec2, tolerance num.Millimetres)
	// RunCase executes a saved test-range case file (P0-S08 format) and
	// checks its expectations.
	RunCase(path string)
}

// New returns a fixture. Until P1-A18 lands it fails the test: a content
// test must not pass against an empty fixture.
func New(tb testing.TB, opts Options) Fixture {
	tb.Helper()
	_ = opts
	tb.Fatalf("combattest: fixture not implemented yet (P1-A18)")
	return nil
}
