// Package band judges build bands G0–G3, qualifying affixes and ruler
// builds (02_requirements/23 §2, §3, §5, §6).
//
// Owner: B line (docs/tasks/README.md §2). P0-S04 fixes the signatures;
// P0-B12 implements them. P0-A16 assembles RulerLoadout output into timeline
// combatants. Judge never reads numeric rulers to decide a band (CBT-B09).
package band

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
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
