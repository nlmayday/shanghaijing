package main

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/sim"
)

// Default runs per cell of the combat commands (P0-D11: PVE cells at least
// 200 seeds per instance, duels at least 1000 games per cell).
const (
	defaultMatrixSeeds   = 200
	defaultDuelSeeds     = 1000
	defaultRotationSeeds = 200 // the dummy phase is drawn per seed (DEC-2026-103)
	defaultExtremeSeeds  = 200 // PVE runs per extreme build, as the G3/G1 scan (P1-D19)
)

// combatCommands are the combat subcommands (P0-D11). They need the loaded
// snapshot (timeline and matrix bindings) and the seed, so they run through
// runCombat instead of the Bundle-only commands map.
var combatCommands = map[string]struct {
	seeds int
	run   func(*sim.CombatEnv, sim.CombatOptions, string) (sim.Report, error)
}{
	"matrix": {defaultMatrixSeeds, func(e *sim.CombatEnv, o sim.CombatOptions, _ string) (sim.Report, error) { return sim.Matrix(e, o) }},
	"duel":   {defaultDuelSeeds, func(e *sim.CombatEnv, o sim.CombatOptions, _ string) (sim.Report, error) { return sim.Duel(e, o) }},
	"rotation": {defaultRotationSeeds, func(e *sim.CombatEnv, o sim.CombatOptions, _ string) (sim.Report, error) {
		return sim.Rotation(e, o)
	}},
	"extreme": {defaultExtremeSeeds, func(e *sim.CombatEnv, o sim.CombatOptions, _ string) (sim.Report, error) {
		return sim.Extreme(e, o)
	}},
	"replay": {1, func(e *sim.CombatEnv, _ sim.CombatOptions, id string) (sim.Report, error) { return sim.Replay(e, id) }},
	// ttk: normal-tier kill times with the starter weapon (ISS-305①, 10 §2.1).
	"ttk": {defaultMatrixSeeds, func(e *sim.CombatEnv, o sim.CombatOptions, _ string) (sim.Report, error) { return sim.TTK(e, o) }},
	// b05-continuous: CBT-B05's continuous metrics (P2-F01, ISS-182) on the
	// P0 duel's seeds; out of range is reported, never an error exit.
	"b05-continuous": {defaultDuelSeeds, nil},
}

// runCombat runs a combat subcommand:
//
//	shj-sim matrix|duel|rotation|extreme [flags] [-seeds n] [-workers n]
//	shj-sim replay <ID> [flags]
func runCombat(cmd string, args []string, stdout, stderr io.Writer) int {
	spec := combatCommands[cmd]
	var id string
	if cmd == "replay" && len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		id, args = args[0], args[1:]
	}
	fs := flag.NewFlagSet("shj-sim "+cmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	configDir := fs.String("config", "data/config", "configuration directory")
	schemaDir := fs.String("schema", "", "schema directory (default: sibling of -config)")
	seed := fs.Uint64("seed", 1, "random seed")
	seeds := fs.Int("seeds", spec.seeds, "runs per cell")
	workers := fs.Int("workers", 0, "parallel workers (0 = number of CPUs)")
	jsonOut := fs.String("json", "", "also write the JSON report to this file")
	mdOut := fs.String("out", "", "write the Markdown report to this file instead of stdout")
	cpuProf := fs.String("cpuprofile", "", "write a CPU profile of the run to this file")
	var overrides multi
	fs.Var(&overrides, "override", "key=value parameter override for this run only (repeatable)")
	extra := newCmdFlags(cmd, fs)
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	run, err := extra.prepare(fs, spec.run, seeds)
	if err != nil {
		fmt.Fprintf(stderr, "shj-sim %s: %v\n", cmd, err)
		return exitUsage
	}
	if id == "" {
		id = fs.Arg(0)
	}
	if cmd == "replay" && id == "" {
		fmt.Fprintln(stderr, "usage: shj-sim replay <ID> [flags]")
		return exitUsage
	}
	if *schemaDir == "" {
		*schemaDir = filepath.Join(filepath.Dir(*configDir), "schema")
	}
	stop, err := startCPUProfile(*cpuProf, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "shj-sim %s: %v\n", cmd, err)
		return exitUsage
	}
	defer stop()
	env, err := loadEnv(*configDir, *schemaDir, overrides)
	if err == nil && env.Snapshot == nil {
		err = fmt.Errorf("no snapshot loaded")
	}
	if err != nil {
		fmt.Fprintf(stderr, "shj-sim %s: %v\n", cmd, err)
		return exitUsage
	}
	ce, err := sim.NewCombatEnv(env.Snapshot, env.Bundle)
	if err != nil {
		fmt.Fprintf(stderr, "shj-sim %s: %v\n", cmd, err)
		return exitBlocked
	}
	rep, err := run(ce, sim.CombatOptions{Seed: *seed, Seeds: *seeds, Workers: *workers}, id)
	if err != nil {
		fmt.Fprintf(stderr, "shj-sim %s: %v\n", cmd, err)
		return exitBlocked
	}
	rep.ConfigHash, rep.ConfigVersion, rep.Seed = env.Identity.ConfigHash, env.Identity.ConfigVersion, *seed
	rep.Overrides, rep.GeneratedAt = overrides, clock.System{}.Now().UTC().Format(time.RFC3339)
	return write(rep, *mdOut, *jsonOut, stdout, stderr)
}

// cmdFlags are the flags of the commands that have their own (duel's P1-D18
// variants, b05-continuous's grid).
type cmdFlags struct {
	duel *duelOpts
	cont *contOpts
}

func newCmdFlags(cmd string, fs *flag.FlagSet) cmdFlags {
	switch cmd {
	case "duel":
		return cmdFlags{duel: newDuelOpts(fs)}
	case "b05-continuous":
		return cmdFlags{cont: newContOpts(fs)}
	}
	return cmdFlags{}
}

// prepare checks the parsed flags and returns the command's run; duel -b05
// without -seeds takes the B05 default.
func (c cmdFlags) prepare(fs *flag.FlagSet, run func(*sim.CombatEnv, sim.CombatOptions, string) (sim.Report, error), seeds *int) (
	func(*sim.CombatEnv, sim.CombatOptions, string) (sim.Report, error), error) {
	switch {
	case c.cont != nil:
		return c.cont.prepare()
	case c.duel != nil:
		seedsSet := false
		fs.Visit(func(f *flag.Flag) { seedsSet = seedsSet || f.Name == "seeds" })
		dr, b05Seeds, err := c.duel.prepare(seedsSet)
		if err != nil {
			return nil, err
		}
		if b05Seeds {
			*seeds = defaultB05Seeds
		}
		return func(e *sim.CombatEnv, o sim.CombatOptions, _ string) (sim.Report, error) { return dr(e, o) }, nil
	}
	return run, nil
}
