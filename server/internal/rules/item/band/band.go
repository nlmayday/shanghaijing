// Package band judges build bands G0–G3, qualifying affixes and ruler
// builds (02_requirements/23 §2, §3, §5, §6).
//
// Owner: B line (docs/tasks/README.md §2). P0-S04 fixes the signatures;
// P0-B12 implements them. P0-A16 assembles RulerLoadout output into timeline
// combatants. Judge never reads numeric rulers to decide a band (CBT-B09).
package band

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
)

// Condition is one band condition and whether the loadout meets it.
type Condition struct {
	ID     string
	Band   build.Band
	Met    bool
	Detail string
}

// Result is a band judgement.
type Result struct {
	FormulaVersion string
	Band           build.Band
	Legal          bool // false for illegal builds, e.g. wrong-sect weapon
	Conditions     []Condition
}

// Params are the band parameters (builds/ tables of CFG-COMBAT,
// DEC-2026-041); P0-B12 adds the fields.
type Params struct {
	FormulaVersion string
}

// Validate checks the parameters.
func (p Params) Validate() error { return contract.NotImplemented("band.Params.Validate") }

// Judge returns the band of a loadout and each condition's state.
func Judge(p Params, lo build.Loadout) (Result, error) {
	return Result{}, contract.NotImplemented("band.Judge")
}

// RulerLoadout returns the deterministic ruler build of a manual, band and
// node (02_requirements/23 §5, §6).
func RulerLoadout(p Params, manual build.ManualID, b build.Band, node build.Node) (build.Loadout, error) {
	return build.Loadout{}, contract.NotImplemented("band.RulerLoadout")
}
