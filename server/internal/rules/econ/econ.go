// Package econ holds reward vectors, budget ledgers, taxes, system minimum
// valuation, vendor prices and risk expectation (02_requirements/00;
// 02_requirements/11).
//
// Owner: B line (docs/tasks/README.md §2). P0-S04 fixes the signatures;
// P0-B13–B15 implement them. Valuer satisfies pk.QualifyingSoulValuer
// structurally; econ does not import pk (the assertion is in a test).
package econ

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
)

// Params are the economy parameters (budget accounts, tax rates, valuation
// table); P0-B13–B15 add the fields.
type Params struct {
	FormulaVersion string
}

// Validate checks the parameters.
func (p Params) Validate() error { return contract.NotImplemented("econ.Params.Validate") }

// Valuer answers valuation queries with fixed parameters.
type Valuer struct {
	p Params
}

// NewValuer binds parameters to a Valuer.
func NewValuer(p Params) Valuer { return Valuer{p: p} }

// MinQualifyingSoulValuation implements pk.QualifyingSoulValuer: the system
// minimum valuation of a wild soul of grade and soul_realm
// (02_requirements/11 §7.6).
func (v Valuer) MinQualifyingSoulValuation(grade build.Grade, realm build.RealmID) (int64, error) {
	return 0, contract.NotImplemented("econ.Valuer.MinQualifyingSoulValuation")
}

// EquipmentMinValuation is an equipment instance's system minimum valuation
// (02_requirements/11 §7.6).
func EquipmentMinValuation(p Params, inst build.EquipmentInstance) (int64, error) {
	return 0, contract.NotImplemented("econ.EquipmentMinValuation")
}

// SoulMinValuation is a soul instance's system minimum valuation
// (02_requirements/11 §7.6).
func SoulMinValuation(p Params, inst build.SoulInstance) (int64, error) {
	return 0, contract.NotImplemented("econ.SoulMinValuation")
}
