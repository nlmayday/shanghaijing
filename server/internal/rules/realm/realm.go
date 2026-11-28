// Package realm holds node anchors, realm multipliers, bare-body stats and
// cultivation formulas (02_requirements/06; 02_requirements/11 §4).
//
// Owner: B line (docs/tasks/README.md §2). P0-S04 fixes the cross-line
// signatures; P0-B01/B02 implement them. A-line code reads anchors (caps,
// defense K, loot) and bare-body sources from here.
package realm

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Params are the realm parameters (realm_nodes, class base stats);
// P0-B01/B02 add the fields.
type Params struct {
	FormulaVersion string
}

// Validate checks the parameters, including the node-table generation rule.
func (p Params) Validate() error { return contract.NotImplemented("realm.Params.Validate") }

// Anchors returns a node's standard attack, HP, defense and K.
func Anchors(p Params, node build.Node) (attr.NodeAnchors, error) {
	return attr.NodeAnchors{}, contract.NotImplemented("realm.Anchors")
}

// RealmOf returns the major realm a node belongs to.
func RealmOf(p Params, node build.Node) (build.RealmID, error) {
	return "", contract.NotImplemented("realm.RealmOf")
}

// RealmMultiplier returns the realm's economy multiplier as an exact radicand
// (02_requirements/11 §4).
func RealmMultiplier(p Params, realm build.RealmID) (num.RealmRadicand, error) {
	return 0, contract.NotImplemented("realm.RealmMultiplier")
}

// NakedSources returns the bare-body stat sources of a class at a node
// (P0-B01).
func NakedSources(p Params, node build.Node, class build.ClassID) ([]attr.Source, error) {
	return nil, contract.NotImplemented("realm.NakedSources")
}
