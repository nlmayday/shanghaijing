package main

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gmapi/calc"
	"github.com/nlmayday/shanghaijing/server/internal/sim"
)

// simInput is what the P0-D12/D13 commands read besides the bundle: the
// snapshot, the seed, the sample size and the repository root (for the B
// line's quest occupancy file while quest content is not entered).
type simInput struct {
	env     *calc.Env
	seed    uint64
	samples int64
	root    string
	// base loads the configuration without overrides (nil when the run has none).
	base func() (*calc.Env, error)
}

// occupancyFile is the quest content input of shj-sim ledger until quest
// rewards are entered (P2, P7).
var occupancyFile = filepath.Join("server", "internal", "rules", "econ", "testdata", "quest_occupancy.txt")

// inputCommands are the subcommands of P0-D12 and P0-D13.
var inputCommands = map[string]func(simInput) (sim.Report, error){
	"loot":       runLoot,
	"growth":     runGrowth,
	"ledger":     runLedger,
	"repair-cap": runRepairCap,
	// crossvalues is the configuration side of make design-check (tools/crosscheck).
	"crossvalues": func(in simInput) (sim.Report, error) { return sim.CrossValues(in.env.Bundle) },
}

func repoRoot(configDir string) string {
	abs, err := filepath.Abs(configDir)
	if err != nil {
		return "."
	}
	return filepath.Dir(filepath.Dir(abs))
}

func snapshotOf(in simInput) (bind.Source, error) {
	if in.env.Snapshot == nil {
		return nil, errors.New("configuration snapshot not loaded")
	}
	return in.env.Snapshot, nil
}

func runLoot(in simInput) (sim.Report, error) {
	for _, p := range []bind.Package{bind.Loot, bind.Item, bind.Soul, bind.Econ} {
		if err := in.env.Bundle.Err(p); err != nil {
			return sim.Report{}, err
		}
	}
	src, err := snapshotOf(in)
	if err != nil {
		return sim.Report{}, err
	}
	return sim.Loot(sim.LootInput{Bundle: in.env.Bundle, Source: src, Seed: in.seed, Samples: in.samples, GenSamples: in.samples, SoulSamples: 10 * in.samples})
}

func runGrowth(in simInput) (sim.Report, error) {
	if err := in.env.Bundle.Err(bind.Realm); err != nil {
		return sim.Report{}, err
	}
	return sim.Growth(sim.GrowthInput{Realm: in.env.Bundle.Realm.Params, Seed: in.seed, Characters: in.samples, Gaps: in.env.Bundle.Gaps[bind.Realm]})
}

func runLedger(in simInput) (sim.Report, error) {
	if err := in.env.Bundle.Err(bind.Econ); err != nil {
		return sim.Report{}, err
	}
	src, err := snapshotOf(in)
	if err != nil {
		return sim.Report{}, err
	}
	notes, err := bind.BudgetNotes(src)
	if err != nil {
		return sim.Report{}, err
	}
	f, err := os.Open(filepath.Join(in.root, occupancyFile))
	if err != nil {
		return sim.Report{}, err
	}
	defer f.Close()
	occ, err := sim.ParseQuestOccupancy(f)
	if err != nil {
		return sim.Report{}, err
	}
	return sim.Ledger(sim.LedgerInput{Params: in.env.Bundle.Econ.Params, Notes: notes, Occupancy: occ})
}

func runRepairCap(in simInput) (sim.Report, error) {
	src, err := snapshotOf(in)
	if err != nil {
		return sim.Report{}, err
	}
	rin, err := sim.NewRepairCapInput(in.env.Bundle, src)
	if err != nil {
		return sim.Report{}, err
	}
	return sim.RepairCap(rin)
}
