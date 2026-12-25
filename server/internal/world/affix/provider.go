package affix

import "github.com/nlmayday/shanghaijing/server/internal/rules/attr"

// Provider is a monster's affix attribute provider (rule D3 way 1): the
// STAT_RATIO modifiers as combat-layer ratio sources, and the current
// SAME_AFFIX_AURA bonus (Aura, from rules/combat.AuraBonus) as a fixed
// source. A change of the aura puts a new provider; nothing is adjusted
// (rule A1).
type Provider struct {
	A    *Affix
	Aura int64
}

var _ attr.SourceProvider = Provider{}

// ProviderKey is the affix provider's key.
var ProviderKey = attr.ProviderKey{Kind: attr.ProviderEffect, ID: providerID}

// ProviderKey implements attr.SourceProvider.
func (Provider) ProviderKey() attr.ProviderKey { return ProviderKey }

// AppendSources implements attr.SourceProvider.
func (p Provider) AppendSources(dst []attr.Source) ([]attr.Source, error) {
	if p.A == nil {
		return dst, nil
	}
	id := attr.SourceID(providerID + ":" + p.A.ID)
	for _, m := range p.A.Mods {
		switch {
		case m.Kind == StatRatio:
			dst = append(dst, attr.Source{ID: id, Group: sourceGroup, Stat: m.Stat, Kind: attr.KindRatio, Layer: attr.LayerCombat, Raw: m.ValueBPS})
		case m.Kind == SameAffixAura && p.Aura > 0:
			dst = append(dst, attr.Source{ID: id + ":aura", Group: sourceGroup, Stat: m.Stat, Kind: attr.KindFixed, Layer: attr.LayerCombat, Raw: p.Aura})
		}
	}
	return dst, nil
}
