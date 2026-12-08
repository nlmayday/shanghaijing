// Package realm holds node anchors, realm multipliers, bare-body stats and
// cultivation formulas (02_requirements/06; 02_requirements/11 §4).
//
// Owner: B line (docs/tasks/README.md §2). P0-S04 fixes the cross-line
// signatures; P0-B01/B02 implement them. A-line code reads anchors (caps,
// defense K, loot) and bare-body sources from here.
//
// Attack sources carry the average attack on attr.StatAtkAverage; attr
// expands it to ATK_MIN and ATK_MAX at the end of aggregation
// (02_requirements/05 §3.2, DEC-2026-056).
package realm

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Source IDs and the group of the bare-body sources.
const (
	SourceGroupBare attr.Group = "realm.bare"
	sourceIDPrefix             = "realm.bare."
)

// Anchors returns a node's standard attack, HP, defense and K.
func Anchors(p Params, node build.Node) (attr.NodeAnchors, error) {
	n, err := p.node(node)
	if err != nil {
		return attr.NodeAnchors{}, err
	}
	return attr.NodeAnchors{Node: n.Node, Realm: n.Realm, Attack: n.Attack, HP: n.HP, Defense: n.Defense, K: n.K}, nil
}

// RealmOf returns the major realm a node belongs to.
func RealmOf(p Params, node build.Node) (build.RealmID, error) {
	n, err := p.node(node)
	if err != nil {
		return "", err
	}
	return n.Realm, nil
}

// RealmMultiplier returns the realm's economy multiplier as an exact radicand
// (02_requirements/11 §4).
func RealmMultiplier(p Params, realm build.RealmID) (num.RealmRadicand, error) {
	r, err := p.realm(realm)
	if err != nil {
		return 0, err
	}
	return r.Radicand, nil
}

// TierMultiplier returns the economy multiplier of the major realm whose
// realm_order is tier (an item's realm_tier, 24 §3.1).
func TierMultiplier(p Params, tier int) (num.RealmRadicand, error) {
	for _, r := range p.Realms {
		if r.Order == tier {
			return r.Radicand, nil
		}
	}
	return 0, fmt.Errorf("%w: realm tier %d", ErrUnknown, tier)
}

// NodeMultiplier returns the economy multiplier of the realm a node belongs to.
func NodeMultiplier(p Params, node build.Node) (num.RealmRadicand, error) {
	n, err := p.node(node)
	if err != nil {
		return 0, err
	}
	return RealmMultiplier(p, n.Realm)
}

// EquipmentShare is the standard-equipment part of a node's anchors.
type EquipmentShare struct {
	Attack  int64
	HP      int64
	Defense int64
}

// StandardEquipmentShare returns the anchors minus the class-neutral bare
// share: what standard equipment carries (02_requirements/06 §4). The class
// coefficient never applies to this part.
func StandardEquipmentShare(p Params, node build.Node) (EquipmentShare, error) {
	n, err := p.node(node)
	if err != nil {
		return EquipmentShare{}, err
	}
	atk, err := p.BareShare.Attack.Apply(n.Attack, p.BareRounding)
	if err != nil {
		return EquipmentShare{}, fmt.Errorf("realm: equipment share attack: %w", err)
	}
	hp, err := p.BareShare.HP.Apply(n.HP, p.BareRounding)
	if err != nil {
		return EquipmentShare{}, fmt.Errorf("realm: equipment share hp: %w", err)
	}
	def, err := p.BareShare.Defense.Apply(n.Defense, p.BareRounding)
	if err != nil {
		return EquipmentShare{}, fmt.Errorf("realm: equipment share defense: %w", err)
	}
	return EquipmentShare{Attack: n.Attack - atk, HP: n.HP - hp, Defense: n.Defense - def}, nil
}

// NakedSources returns the bare-body stat sources of a class at a node
// (02_requirements/06 §4, §4.1): anchor × bare share × class coefficient for
// attack, HP and defense, plus base MP and base move speed × coefficient.
func NakedSources(p Params, node build.Node, class build.ClassID) ([]attr.Source, error) {
	n, err := p.node(node)
	if err != nil {
		return nil, err
	}
	c, err := p.class(class)
	if err != nil {
		return nil, err
	}
	atk, err := bare(n.Attack, p.BareShare.Attack, c.AttackRatio, p.BareRounding)
	if err != nil {
		return nil, fmt.Errorf("realm: bare attack: %w", err)
	}
	hp, err := bare(n.HP, p.BareShare.HP, c.HPRatio, p.BareRounding)
	if err != nil {
		return nil, fmt.Errorf("realm: bare hp: %w", err)
	}
	def, err := bare(n.Defense, p.BareShare.Defense, c.DefenseRatio, p.BareRounding)
	if err != nil {
		return nil, fmt.Errorf("realm: bare defense: %w", err)
	}
	move, err := c.MoveSpeedRatio.Apply(p.BaseMoveSpeed, p.BareRounding)
	if err != nil {
		return nil, fmt.Errorf("realm: bare move speed: %w", err)
	}
	return []attr.Source{
		bareSource(attr.StatAtkAverage, atk),
		bareSource(attr.StatHPMax, hp),
		bareSource(attr.StatDef, def),
		bareSource(attr.StatMPMax, c.BaseMP),
		bareSource(attr.StatMoveSpeed, move),
	}, nil
}

func bare(anchor int64, share num.BPS, ratio num.RatioFP, mode num.Rounding) (int64, error) {
	scaled, err := num.SafeMul(anchor, int64(share))
	if err != nil {
		return 0, err
	}
	return num.MulDiv(scaled, int64(ratio), num.BPSScale*num.RatioScale, mode)
}

func bareSource(stat attr.StatID, v int64) attr.Source {
	return attr.Source{
		ID:    attr.SourceID(sourceIDPrefix + string(stat)),
		Group: SourceGroupBare,
		Stat:  stat,
		Kind:  attr.KindFixed,
		Layer: attr.LayerPermanent,
		Raw:   v,
	}
}
