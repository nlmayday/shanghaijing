package loot

import (
	"errors"
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	rloot "github.com/nlmayday/shanghaijing/server/internal/rules/loot"
)

// ErrUnsupported: the death needs something this phase does not build
// (party ownership, P4; cave essence, later phases).
var ErrUnsupported = errors.New("loot: not supported in this phase")

// Planner turns a frozen death into its kill settlement plan (CONTRACT.md
// §4). It calls rules/loot.ResolveDeath and rules/item.Generate and only
// assembles their results: no formula lives here. Plan is pure: the same
// Death always gives the same plan.
type Planner struct {
	rules       Rules
	attributors Attributors
	streams     contract.Streams
}

// NewPlanner returns a planner over r with the default strategies and the
// platform random streams (RNG_LOOT, RNG_GEN).
func NewPlanner(r Rules) Planner {
	return Planner{rules: r, attributors: DefaultAttributors(), streams: contract.PlatformStreams{}}
}

// WithAttributors returns a copy using a (the game server adds CONTRIBUTION).
func (p Planner) WithAttributors(a Attributors) Planner {
	p.attributors = a
	return p
}

// Rules returns the planner's configuration.
func (p Planner) Rules() Rules { return p.rules }

// Plan builds, hashes and validates the plan of d.
func (p Planner) Plan(d Death) (lootplan.Plan, error) {
	prof, ok := p.rules.Profiles[d.Source.LootProfileID]
	if !ok {
		return lootplan.Plan{}, fmt.Errorf("%w: %q", ErrNoProfile, d.Source.LootProfileID)
	}
	at, err := p.attributors.For(prof.Rule) // by the profile's ownership, never by tier
	if err != nil {
		return lootplan.Plan{}, fmt.Errorf("loot: death %s: %w", d.Death, err)
	}
	attr, err := at.Attribute(d.Engagement)
	if err != nil {
		return lootplan.Plan{}, fmt.Errorf("loot: death %s: attribute: %w", d.Death, err)
	}
	src := d.Source
	src.Tier = string(prof.Tier)
	ev := rloot.DeathEvent{EventID: uint64(d.Death), MonsterID: src.MonsterTemplateID, Tier: prof.Tier,
		Node: build.Node(src.Node), Region: src.Region, MapID: src.MapID, Eligible: len(attr.Eligible),
		Luck: d.Luck, AutoBattle: d.AutoBattle, GenEventIDs: d.GenEventIDs}
	res, err := rloot.ResolveDeath(p.rules.Loot, ev, p.streams)
	if err != nil {
		return lootplan.Plan{}, fmt.Errorf("loot: death %s: resolve: %w", d.Death, err)
	}
	plan := lootplan.Plan{DeathEvent: d.Death, KilledAtUnixMs: d.KilledAtUnixMs, Source: src,
		SeedVersion: lootplan.CurrentSeedVersion(), ConfigHash: p.rules.ConfigHash, FormulaVersion: res.FormulaVersion,
		GenEventIDs: slices.Clone(d.GenEventIDs), Attribution: attr}
	a := assembler{p: p, prof: prof, d: d, plan: &plan}
	if err := a.assemble(res); err != nil {
		return lootplan.Plan{}, fmt.Errorf("loot: death %s: %w", d.Death, err)
	}
	if plan.PlanHash, err = plan.Hash(); err != nil {
		return lootplan.Plan{}, err
	}
	if err := plan.Validate(); err != nil {
		return lootplan.Plan{}, fmt.Errorf("loot: death %s: %w", d.Death, err)
	}
	return plan, nil
}
