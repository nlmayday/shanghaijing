package attrs

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
)

// Base is the base stats every character carries besides the bare body
// (realm.BaseStats: crit rate and multiplier, MP_REGEN). The simulator's
// bare body uses the same realm.CharacterSources.
type Base = realm.BaseStats

// Realm is the realm-and-class provider: the bare body of a class at a
// node (realm.NakedSources, 02_requirements/06 §4, §4.1) plus Base. It
// changes on breakthrough or class change: put a new one.
type Realm struct {
	Params realm.Params
	Node   build.Node
	Class  build.ClassID
	Base   Base
}

var _ attr.SourceProvider = Realm{}

// ProviderKey implements attr.SourceProvider.
func (Realm) ProviderKey() attr.ProviderKey {
	return attr.ProviderKey{Kind: attr.ProviderRealm, ID: "realm"}
}

// AppendSources implements attr.SourceProvider.
func (r Realm) AppendSources(dst []attr.Source) ([]attr.Source, error) {
	src, err := realm.CharacterSources(r.Params, r.Node, r.Class, r.Base)
	if err != nil {
		return dst, fmt.Errorf("attrs: realm: %w", err)
	}
	return append(dst, src...), nil
}

// GM is the GM attribute override (gm SetAttributes, P1-D07): its sources
// join the aggregation like any other; changing or clearing it puts a new
// provider and the panel is recomputed from scratch, never reversed.
type GM struct {
	Sources []attr.Source
}

var _ attr.SourceProvider = GM{}

// GMKey is the GM provider's key.
var GMKey = attr.ProviderKey{Kind: attr.ProviderEffect, ID: "gm"}

// ProviderKey implements attr.SourceProvider.
func (GM) ProviderKey() attr.ProviderKey { return GMKey }

// AppendSources implements attr.SourceProvider.
func (g GM) AppendSources(dst []attr.Source) ([]attr.Source, error) {
	return append(dst, g.Sources...), nil
}

// Monster is a monster's model panel at a node and tier (02_requirements/10
// §2 through matrix.MonsterPanel): HP, DEF and the attack interval
// bounds, no crit, penetration or regeneration; and its basic attack
// interval. The panel is the entity's base: effects add combat sources on
// top (attr.WithCombatSources).
func Monster(p matrix.Params, tier string, a attr.NodeAnchors) (attr.Snapshot, num.Millis, error) {
	m, err := matrix.MonsterPanel(p, tier, a)
	if err != nil {
		return attr.Snapshot{}, 0, fmt.Errorf("attrs: monster %s: %w", tier, err)
	}
	var s attr.Snapshot
	s.Layer = attr.LayerCombat
	for _, v := range []struct {
		id attr.StatID
		v  int64
	}{{attr.StatHPMax, m.HP}, {attr.StatDef, m.DEF}, {attr.StatAtkMin, m.AttackMin}, {attr.StatAtkMax, m.AttackMax}} {
		i, _ := v.id.Index()
		s.Values[i] = v.v
	}
	return s, m.Interval, nil
}
