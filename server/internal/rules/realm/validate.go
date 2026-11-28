package realm

import (
	"errors"
	"fmt"
	"math/big"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// ErrInvalidParams marks a parameter set that fails Validate.
var ErrInvalidParams = errors.New("realm: invalid params")

// ErrUnknown marks a node, realm or class missing from the parameters.
var ErrUnknown = errors.New("realm: unknown id")

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidParams, fmt.Sprintf(format, a...))
}

// Validate checks the parameters, including the node-table generation rule
// round(first × 2^(i/NodesPerRealm)) for every anchor column
// (02_requirements/06 §3; 06_data/04 §5.1, §5.6).
func (p Params) Validate() error {
	if p.FormulaVersion == "" {
		return invalid("empty formula version")
	}
	if p.NodesPerRealm <= 0 {
		return invalid("nodes per realm %d", p.NodesPerRealm)
	}
	if err := p.validateRealms(); err != nil {
		return err
	}
	if err := p.validateNodes(); err != nil {
		return err
	}
	if err := p.validateGeneration(); err != nil {
		return err
	}
	if err := p.validateClasses(); err != nil {
		return err
	}
	return p.validateCultivation()
}

func (p Params) validateRealms() error {
	if len(p.Realms) == 0 {
		return invalid("no realms")
	}
	seen := map[build.RealmID]bool{}
	for i, r := range p.Realms {
		if r.Realm == "" || seen[r.Realm] {
			return invalid("realm %q empty or duplicated", r.Realm)
		}
		seen[r.Realm] = true
		if r.Order != i+1 {
			return invalid("realm %s order %d, want %d", r.Realm, r.Order, i+1)
		}
		if !r.Radicand.Valid() {
			return invalid("realm %s radicand %d", r.Realm, r.Radicand)
		}
	}
	return nil
}

func (p Params) validateNodes() error {
	n := p.NodesPerRealm
	if len(p.Nodes) != n*len(p.Realms) {
		return invalid("%d nodes for %d realms of %d", len(p.Nodes), len(p.Realms), n)
	}
	for i, row := range p.Nodes {
		if row.Node != build.Node(i+1) {
			return invalid("node at index %d is %d", i, row.Node)
		}
		realm := p.Realms[i/n]
		if row.Realm != realm.Realm || row.Stage != i%n+1 {
			return invalid("node %d realm %s stage %d, want %s stage %d", row.Node, row.Realm, row.Stage, realm.Realm, i%n+1)
		}
		if row.Attack <= 0 || row.HP <= 0 || row.Defense <= 0 || row.K <= 0 || row.CultivationRequired < 0 {
			return invalid("node %d has non-positive values", row.Node)
		}
		if i > 0 {
			prev := p.Nodes[i-1]
			if row.Attack <= prev.Attack || row.HP <= prev.HP || row.Defense <= prev.Defense || row.K <= prev.K {
				return invalid("node %d not strictly above node %d", row.Node, prev.Node)
			}
		}
		if i%n == 0 && row.Attack != p.Nodes[0].Attack*int64(realm.Radicand) {
			return invalid("realm %s radicand %d does not match first attack %d", realm.Realm, realm.Radicand, row.Attack)
		}
	}
	return nil
}

func (p Params) validateGeneration() error {
	first := p.Nodes[0]
	for i, row := range p.Nodes {
		cols := [...]struct {
			name      string
			base, got int64
		}{{"attack", first.Attack, row.Attack}, {"hp", first.HP, row.HP}, {"defense", first.Defense, row.Defense}, {"k", first.K, row.K}}
		for _, c := range cols {
			want := roundPow2Frac(c.base, i, p.NodesPerRealm)
			if c.got != want {
				return invalid("node %d %s %d, generation rule gives %d", row.Node, c.name, c.got, want)
			}
		}
	}
	return nil
}

func (p Params) validateClasses() error {
	if len(p.Classes) == 0 {
		return invalid("no classes")
	}
	seen := map[build.ClassID]bool{}
	for _, c := range p.Classes {
		if c.Class == "" || seen[c.Class] {
			return invalid("class %q empty or duplicated", c.Class)
		}
		seen[c.Class] = true
		if c.HPRatio <= 0 || c.AttackRatio <= 0 || c.DefenseRatio <= 0 || c.MoveSpeedRatio <= 0 || c.BaseMP < 0 {
			return invalid("class %s has non-positive coefficients", c.Class)
		}
	}
	for _, s := range []num.BPS{p.BareShare.Attack, p.BareShare.HP, p.BareShare.Defense} {
		if !s.IsProbability() {
			return invalid("bare share %d out of 0..10000", s)
		}
	}
	if p.BaseMoveSpeed <= 0 {
		return invalid("base move speed %d", p.BaseMoveSpeed)
	}
	if !p.BareRounding.Valid() {
		return invalid("bare rounding %v", p.BareRounding)
	}
	return nil
}

// roundPow2Frac returns round-half-up(base × 2^(i/n)) exactly: with
// s = floor((2·base)·2^(i/n)) = floor nth root of (2·base)^n·2^i, the
// rounded value is floor((s+1)/2).
func roundPow2Frac(base int64, i, n int) int64 {
	t := new(big.Int).Exp(big.NewInt(2*base), big.NewInt(int64(n)), nil)
	t.Lsh(t, uint(i))
	s := nthRootFloor(t, n)
	s.Add(s, big.NewInt(1))
	s.Rsh(s, 1)
	return s.Int64()
}

// nthRootFloor returns floor(t^(1/n)) for t ≥ 0 by binary search.
func nthRootFloor(t *big.Int, n int) *big.Int {
	lo, hi := big.NewInt(0), new(big.Int).Lsh(big.NewInt(1), uint(t.BitLen()/n+1))
	exp := big.NewInt(int64(n))
	one := big.NewInt(1)
	for lo.Cmp(hi) < 0 {
		mid := new(big.Int).Add(lo, hi)
		mid.Add(mid, one)
		mid.Rsh(mid, 1)
		if new(big.Int).Exp(mid, exp, nil).Cmp(t) <= 0 {
			lo = mid
		} else {
			hi = mid.Sub(mid, one)
		}
	}
	return lo
}

func (p Params) node(node build.Node) (NodeRow, error) {
	if len(p.Nodes) == 0 || node < p.Nodes[0].Node || node > p.Nodes[len(p.Nodes)-1].Node {
		return NodeRow{}, fmt.Errorf("%w: node %d", ErrUnknown, node)
	}
	row := p.Nodes[int(node-p.Nodes[0].Node)]
	if row.Node != node {
		return NodeRow{}, fmt.Errorf("%w: node table not contiguous at %d", ErrInvalidParams, node)
	}
	return row, nil
}

func (p Params) realm(id build.RealmID) (RealmRow, error) {
	for _, r := range p.Realms {
		if r.Realm == id {
			return r, nil
		}
	}
	return RealmRow{}, fmt.Errorf("%w: realm %q", ErrUnknown, id)
}

func (p Params) class(id build.ClassID) (ClassBase, error) {
	for _, c := range p.Classes {
		if c.Class == id {
			return c, nil
		}
	}
	return ClassBase{}, fmt.Errorf("%w: class %q", ErrUnknown, id)
}
