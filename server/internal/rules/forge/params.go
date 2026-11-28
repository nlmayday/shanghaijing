package forge

import (
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// ErrInvalidParams marks a parameter set that fails Validate.
var ErrInvalidParams = errors.New("forge: invalid params")

// ErrUnknown marks a node, realm, slot or level missing from Params.
var ErrUnknown = errors.New("forge: unknown id")

// ErrBadInput marks an input a formula refuses outright (not a business
// rejection, which is reported in ProcessResult.RejectReason).
var ErrBadInput = errors.New("forge: bad input")

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidParams, fmt.Sprintf(format, a...))
}

// NodeRow is the part of realm_nodes production needs.
type NodeRow struct {
	Node   build.Node
	Realm  build.RealmID
	Attack int64 // node attack anchor A_node
}

// RealmRow joins realms (order, r) with refine_material (the realm's
// material and its base equivalent, 02_requirements/00 §8).
type RealmRow struct {
	Realm      build.RealmID
	Order      int
	Radicand   num.RealmRadicand // r_item = sqrt(Radicand)
	Material   build.MaterialID
	Equivalent int64 // base equivalent of one unit (青石砂 = 1)
}

// SlotWeight is slots.weight_bps.
type SlotWeight struct {
	Slot   build.SlotID
	Weight num.BPS
}

// LevelRow is one enhance_levels row.
type LevelRow struct {
	Level       int
	Bonus       num.BPS // cumulative base-stat bonus
	SetBaseCost int64   // full-set base cost of this level (base_cost)
}

// Params are the production parameters (enhance_levels, inherit_rules,
// reforge_rules, craft_recipes, refine_material, salvage_rules).
type Params struct {
	FormulaVersion      string
	Nodes               []NodeRow
	Realms              []RealmRow
	Slots               []SlotWeight
	Levels              []LevelRow // levels 1..max in order
	GoldPerMaterial     int64      // gold_per_material (12)
	NodeRefAttack       int64      // node_formula reference attack (1600)
	MinMaterialPerLevel int64      // at least this many materials per piece per level

	Inherit InheritParams
	Craft   CraftParams
}

func (p Params) node(n build.Node) (NodeRow, error) {
	for _, r := range p.Nodes {
		if r.Node == n {
			return r, nil
		}
	}
	return NodeRow{}, fmt.Errorf("%w: node %d", ErrUnknown, n)
}

func (p Params) realm(id build.RealmID) (RealmRow, error) {
	for _, r := range p.Realms {
		if r.Realm == id {
			return r, nil
		}
	}
	return RealmRow{}, fmt.Errorf("%w: realm %q", ErrUnknown, id)
}

func (p Params) realmOfNode(n build.Node) (RealmRow, error) {
	nr, err := p.node(n)
	if err != nil {
		return RealmRow{}, err
	}
	return p.realm(nr.Realm)
}

func (p Params) slotWeight(s build.SlotID) (num.BPS, error) {
	for _, w := range p.Slots {
		if w.Slot == s {
			return w.Weight, nil
		}
	}
	return 0, fmt.Errorf("%w: slot %q", ErrUnknown, s)
}

func (p Params) maxLevel() int { return len(p.Levels) }

// Validate checks the parameters.
func (p Params) Validate() error {
	if p.FormulaVersion == "" || p.GoldPerMaterial <= 0 || p.NodeRefAttack <= 0 || p.MinMaterialPerLevel < 0 {
		return invalid("formula version, gold per material, reference attack or minimum missing")
	}
	if len(p.Nodes) == 0 || len(p.Realms) == 0 || len(p.Slots) == 0 || len(p.Levels) == 0 {
		return invalid("nodes, realms, slots or levels missing")
	}
	for _, n := range p.Nodes {
		if _, err := p.realm(n.Realm); err != nil || n.Attack <= 0 {
			return invalid("node %d realm %q attack %d", n.Node, n.Realm, n.Attack)
		}
	}
	for i, r := range p.Realms {
		if r.Order != i+1 || !r.Radicand.Valid() || r.Material == "" || r.Equivalent <= 0 {
			return invalid("realm %s incomplete", r.Realm)
		}
	}
	var prev num.BPS
	for i, l := range p.Levels {
		if l.Level != i+1 || l.Bonus <= prev || l.SetBaseCost <= 0 {
			return invalid("enhance level %d", l.Level)
		}
		prev = l.Bonus
	}
	if err := p.Inherit.validate(p); err != nil {
		return err
	}
	return p.Craft.validate(p)
}
