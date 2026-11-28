package main

import (
	"github.com/nlmayday/shanghaijing/server/internal/sim"
)

// The P0-D14 subcommands register here so main.go stays a thin registry.
func init() {
	inputCommands["graduation"] = runGraduation
	inputCommands["economy"] = runEconomy
	inputCommands["graduation-conds"] = runGraduationConds
	inputCommands["graduation-grid"] = runGraduationGrid
}

// runGraduationConds is shj-sim graduation-conds: the G2/G3 condition
// decomposition and direction scans (analysis only).
func runGraduationConds(in simInput) (sim.Report, error) {
	ci, err := condInputOf(in)
	if err != nil {
		return sim.Report{}, err
	}
	return sim.GraduationConds(ci)
}

// runGraduationGrid is shj-sim graduation-grid: the real set floor × set
// replacement rate grid after DEC-2026-095 (analysis only).
func runGraduationGrid(in simInput) (sim.Report, error) {
	ci, err := condInputOf(in)
	if err != nil {
		return sim.Report{}, err
	}
	return sim.GraduationGrid(ci)
}

func condInputOf(in simInput) (sim.CondInput, error) {
	src, err := snapshotOf(in)
	if err != nil {
		return sim.CondInput{}, err
	}
	gin, err := sim.NewGraduationInput(in.env.Bundle, src)
	if err != nil {
		return sim.CondInput{}, err
	}
	gin.Seed, gin.Characters = in.seed, in.samples
	return sim.NewCondInput(gin, src)
}

// runGraduation is shj-sim graduation; with overrides it also runs the
// base configuration and lists the before and after (BG-10).
func runGraduation(in simInput) (sim.Report, error) {
	src, err := snapshotOf(in)
	if err != nil {
		return sim.Report{}, err
	}
	gin, err := sim.NewGraduationInput(in.env.Bundle, src)
	if err != nil {
		return sim.Report{}, err
	}
	gin.Seed, gin.Characters = in.seed, in.samples
	if in.base == nil {
		return sim.Graduation(gin)
	}
	base, err := in.base()
	if err != nil {
		return sim.Report{}, err
	}
	bsrc, err := snapshotOf(simInput{env: base})
	if err != nil {
		return sim.Report{}, err
	}
	bin, err := sim.NewGraduationInput(base.Bundle, bsrc)
	if err != nil {
		return sim.Report{}, err
	}
	bin.Seed, bin.Characters = in.seed, in.samples
	return sim.GraduationWithBase(gin, &bin)
}

// runEconomy is shj-sim economy: the 365-day skeleton's base scenario.
func runEconomy(in simInput) (sim.Report, error) {
	src, err := snapshotOf(in)
	if err != nil {
		return sim.Report{}, err
	}
	ein, err := sim.NewEconomyInput(in.env.Bundle, src)
	if err != nil {
		return sim.Report{}, err
	}
	ein.Seed = in.seed
	return sim.Economy(ein)
}
