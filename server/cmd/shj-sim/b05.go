package main

import (
	"flag"
	"fmt"
	"slices"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
	"github.com/nlmayday/shanghaijing/server/internal/sim"
)

// defaultB05Seeds is the seeds per input of duel -b05 (04 §10.3: at least
// 200 random seeds per input; each seed is played with A on either side).
const defaultB05Seeds = 200

// b05Parts are the parts of duel -b05 (-parts).
var b05Parts = []string{"same", "cross", "sensitivity", "yufeng", "team", "mobility"}

// duelOpts are shj-sim duel's P1-D18 flags:
//
//	shj-sim duel [-opening near|far] [-terrain open|obstacle|objective] [-policy fixed|high] [-cross-tier]
//	shj-sim duel -b05 [-bands G1,..] [-ends MID,..] [-manuals a,b,..] [-opening ..] [-terrain ..] [-policy ..] [-parts same,cross,..]
//
// Without -b05 each variant flag takes one value; with it, comma lists
// narrow the CBT-B05 grid (default: everything).
type duelOpts struct {
	b05, crossTier                                        bool
	opening, terrain, policy, bands, ends, manuals, parts string
}

func newDuelOpts(fs *flag.FlagSet) *duelOpts {
	d := &duelOpts{}
	fs.BoolVar(&d.b05, "b05", false, "CBT-B05 report: same-band grid, cross-tier, sensitivity, 御风 cells, 5v5, displacement column")
	fs.BoolVar(&d.crossTier, "cross-tier", false, "cross-tier duels: B at G1, A above it")
	fs.StringVar(&d.opening, "opening", "", "near or far (with -b05: a comma list)")
	fs.StringVar(&d.terrain, "terrain", "", "open, obstacle or objective (with -b05: a comma list)")
	fs.StringVar(&d.policy, "policy", "", "fixed or high (with -b05: a comma list)")
	fs.StringVar(&d.bands, "bands", "", "-b05: bands (comma list; default duels.bands)")
	fs.StringVar(&d.ends, "ends", "", "-b05: band ends (comma list; default duels.ends)")
	fs.StringVar(&d.manuals, "manuals", "", "-b05: manuals whose pairs to run (comma list; default all)")
	fs.StringVar(&d.parts, "parts", "", "-b05: parts (comma list of "+strings.Join(b05Parts, ",")+"; default all)")
	return d
}

func list(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ",")
}

func typed[T ~string](s string, allowed []T, name string) ([]T, error) {
	var out []T
	for _, x := range list(s) {
		if !slices.Contains(allowed, T(x)) {
			return nil, fmt.Errorf("-%s %q: want one of %v", name, x, allowed)
		}
		out = append(out, T(x))
	}
	return out, nil
}

// options checks the flags and returns the B05 options.
func (d *duelOpts) options() (sim.B05Options, error) {
	var b sim.B05Options
	var err error
	if b.Openings, err = typed(d.opening, sim.Openings, "opening"); err != nil {
		return b, err
	}
	if b.Terrains, err = typed(d.terrain, sim.Terrains, "terrain"); err != nil {
		return b, err
	}
	if b.Strategies, err = typed(d.policy, sim.Strategies, "policy"); err != nil {
		return b, err
	}
	parts, err := typed(d.parts, b05Parts, "parts")
	if err != nil {
		return b, err
	}
	if len(parts) == 0 {
		parts = b05Parts
	}
	b.SameBand, b.CrossTier, b.Sensitivity = slices.Contains(parts, "same"), slices.Contains(parts, "cross"), slices.Contains(parts, "sensitivity")
	b.Yufeng, b.Team, b.Mobility = slices.Contains(parts, "yufeng"), slices.Contains(parts, "team"), slices.Contains(parts, "mobility")
	for _, x := range list(d.bands) {
		b.Bands = append(b.Bands, build.Band(x))
	}
	for _, x := range list(d.ends) {
		b.Ends = append(b.Ends, matrix.BandEnd(x))
	}
	ms := list(d.manuals)
	for i := range ms {
		for j := i + 1; j < len(ms); j++ {
			b.Pairs = append(b.Pairs, [2]build.ManualID{build.ManualID(ms[i]), build.ManualID(ms[j])})
		}
	}
	return b, nil
}

// variant is the single duel variant of a plain duel run.
func (d *duelOpts) variant(b sim.B05Options) (sim.DuelVariant, error) {
	if len(b.Openings) > 1 || len(b.Terrains) > 1 || len(b.Strategies) > 1 {
		return sim.DuelVariant{}, fmt.Errorf("without -b05, -opening, -terrain and -policy take one value each")
	}
	var v sim.DuelVariant
	if len(b.Openings) == 1 {
		v.Opening = b.Openings[0]
	}
	if len(b.Terrains) == 1 {
		v.Terrain = b.Terrains[0]
	}
	if len(b.Strategies) == 1 {
		v.Strategy = b.Strategies[0]
	}
	if d.crossTier {
		v.BandB = "G1"
	}
	return v, nil
}

// prepare checks the flags; it returns the run of the duel command.
func (d *duelOpts) prepare(seedsSet bool) (func(*sim.CombatEnv, sim.CombatOptions) (sim.Report, error), bool, error) {
	b, err := d.options()
	if err != nil {
		return nil, false, err
	}
	if d.b05 {
		if b.Pairs == nil && d.manuals != "" {
			return nil, false, fmt.Errorf("-manuals needs at least two manuals")
		}
		return func(e *sim.CombatEnv, o sim.CombatOptions) (sim.Report, error) { return sim.B05(e, o, b) }, !seedsSet, nil
	}
	v, err := d.variant(b)
	if err != nil {
		return nil, false, err
	}
	return func(e *sim.CombatEnv, o sim.CombatOptions) (sim.Report, error) { return sim.DuelV(e, o, v) }, false, nil
}
