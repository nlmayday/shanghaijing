package main

import (
	"flag"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
	"github.com/nlmayday/shanghaijing/server/internal/sim"
)

// contOpts are shj-sim b05-continuous's flags (P2-F01, ISS-182):
//
//	shj-sim b05-continuous [-bands G1,..] [-ends MID,..] [-manuals a,b,..] [-seeds n]
//
// -seeds defaults to the P0 duel's (1000 games per ordered duel); the
// kill-time ratio runs the same count per class.
type contOpts struct {
	bands, ends, manuals string
}

func newContOpts(fs *flag.FlagSet) *contOpts {
	c := &contOpts{}
	fs.StringVar(&c.bands, "bands", "", "bands (comma list; default duels.bands)")
	fs.StringVar(&c.ends, "ends", "", "band ends (comma list; default duels.ends)")
	fs.StringVar(&c.manuals, "manuals", "", "manuals whose pairings to run (comma list of at least two; default all)")
	return c
}

// prepare checks the flags and returns the run.
func (c *contOpts) prepare() (func(*sim.CombatEnv, sim.CombatOptions, string) (sim.Report, error), error) {
	var opt sim.ContinuousOptions
	for _, x := range list(c.bands) {
		opt.Bands = append(opt.Bands, build.Band(x))
	}
	for _, x := range list(c.ends) {
		opt.Ends = append(opt.Ends, matrix.BandEnd(x))
	}
	for _, x := range list(c.manuals) {
		opt.Manuals = append(opt.Manuals, build.ManualID(x))
	}
	if c.manuals != "" && len(opt.Manuals) < 2 {
		return nil, fmt.Errorf("-manuals needs at least two manuals")
	}
	return func(e *sim.CombatEnv, o sim.CombatOptions, _ string) (sim.Report, error) {
		return sim.B05Continuous(e, o, opt)
	}, nil
}
