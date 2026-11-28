// Package pk holds crime, red-name tiers, confiscation, soul-drop rates and
// cave collateral (02_requirements/12 §4–§8).
//
// Owner: A line (docs/tasks/README.md §2). P0-S04 fixes the signatures;
// P0-A12 implements them. pk does not import rules/econ: it declares the
// valuation it needs as QualifyingSoulValuer (AGENTS.md §5, interface at the
// consumer) and econ.Valuer satisfies it.
package pk

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
)

// CaveID identifies a cave (02_requirements/10 §3.6).
type CaveID string

// QualifyingSoulValuer returns the system minimum valuation of a wild soul of
// the given grade and soul_realm (02_requirements/11 §7.6). Collateral reads
// only this value, never trade prices (02_requirements/12 §8).
type QualifyingSoulValuer interface {
	MinQualifyingSoulValuation(grade build.Grade, realm build.RealmID) (int64, error)
}

// CollateralQuote is one collateral share for a cave entry.
type CollateralQuote struct {
	FormulaVersion string
	Cave           CaveID
	Grade          build.Grade   // cave's minimum qualifying grade
	Realm          build.RealmID // realm of the cave's region
	Amount         int64         // spirit stones per entry
}

// Params are the pk parameters (crime, tiers, drop rates, cave entry
// rules); P0-A12 adds the fields.
type Params struct {
	FormulaVersion string
}

// Validate checks the parameters.
func (p Params) Validate() error { return contract.NotImplemented("pk.Params.Validate") }

// QuoteCollateral prices one collateral share for a cave (P0-A12).
func QuoteCollateral(p Params, cave CaveID, v QualifyingSoulValuer) (CollateralQuote, error) {
	return CollateralQuote{}, contract.NotImplemented("pk.QuoteCollateral")
}
