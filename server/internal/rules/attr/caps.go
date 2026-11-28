package attr

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// validateCaps checks the cap table: known stats (ATK_MIN and ATK_MAX are
// capped through ATK_AVG), a valid basis, non-negative caps, combat ≥
// permanent, a zero permanent cap on stats without permanent sources, and at
// most one row per (stat, condition).
func (p Params) validateCaps() error {
	seen := make(map[StatCap]bool, len(p.Caps))
	for _, c := range p.Caps {
		switch {
		case c.Stat == StatAtkMin || c.Stat == StatAtkMax:
			return fmt.Errorf("%w: cap %s: cap the average through %s", ErrInvalidParams, c.Stat, StatAtkAverage)
		case !validStat(c.Stat):
			return fmt.Errorf("%w: cap on unknown stat %q", ErrInvalidParams, c.Stat)
		case c.Basis < CapAbsolute || c.Basis > CapDefenseAnchor:
			return fmt.Errorf("%w: cap %s: invalid basis %d", ErrInvalidParams, c.Stat, c.Basis)
		case c.Permanent < 0 || c.Combat < 0 || c.Min < 0:
			return fmt.Errorf("%w: cap %s: negative value", ErrInvalidParams, c.Stat)
		case c.NoPermanentSource && c.Permanent != 0:
			return fmt.Errorf("%w: cap %s: no permanent source but permanent cap %d", ErrInvalidParams, c.Stat, c.Permanent)
		case c.Combat < c.Permanent:
			return fmt.Errorf("%w: cap %s: combat cap below permanent cap", ErrInvalidParams, c.Stat)
		}
		key := StatCap{Stat: c.Stat, Condition: c.Condition}
		if seen[key] {
			return fmt.Errorf("%w: cap %s condition %q listed twice", ErrInvalidParams, c.Stat, c.Condition)
		}
		seen[key] = true
	}
	return nil
}

// capRule returns the cap row of a stat: the row whose condition holds wins
// over the unconditional row.
func (p Params) capRule(stat StatID, conds []ConditionTag) (StatCap, bool) {
	var def StatCap
	found := false
	for _, c := range p.Caps {
		if c.Stat != stat {
			continue
		}
		if c.Condition == "" {
			def, found = c, true
			continue
		}
		if holds([]ConditionTag{c.Condition}, conds) {
			return c, true
		}
	}
	return def, found
}

// noPermanentSource reports whether any cap row forbids permanent sources.
func (p Params) noPermanentSource(stat StatID) bool {
	for _, c := range p.Caps {
		if c.Stat == stat && c.NoPermanentSource {
			return true
		}
	}
	return false
}

// checkAnchors fails when an anchor-relative cap has no anchor to scale by.
func (p Params) checkAnchors(a NodeAnchors) error {
	for _, c := range p.Caps {
		if c.Basis != CapAbsolute && anchorOf(c.Basis, a) <= 0 {
			return fmt.Errorf("%w: cap %s needs the node anchors in the context", ErrInvalidParams, c.Stat)
		}
	}
	return nil
}

func anchorOf(b CapBasis, a NodeAnchors) int64 {
	switch b {
	case CapAttackAnchor:
		return a.Attack
	case CapHPAnchor:
		return a.HP
	case CapDefenseAnchor:
		return a.Defense
	}
	return 0
}

// resolve turns a cap value into the stat's unit. Anchor-relative caps are
// floor(anchor × bps / 10000) so a cap never exceeds the documented share.
func resolve(c StatCap, v int64, a NodeAnchors) (int64, error) {
	if c.Basis == CapAbsolute {
		return v, nil
	}
	return num.MulDiv(anchorOf(c.Basis, a), v, num.BPSScale, num.Floor)
}

// layerCaps resolves the permanent and combat caps of a row.
func layerCaps(c StatCap, a NodeAnchors) (int64, int64, error) {
	pc, err := resolve(c, c.Permanent, a)
	if err != nil {
		return 0, 0, err
	}
	cc, err := resolve(c, c.Combat, a)
	return pc, cc, err
}

// scaleBy returns v × num / den floored, or v when den is not positive.
func scaleBy(v, numer, den int64) int64 {
	if den <= 0 || numer >= den {
		return v
	}
	out, err := num.MulDiv(v, numer, den, num.Floor)
	if err != nil {
		return v
	}
	return out
}
