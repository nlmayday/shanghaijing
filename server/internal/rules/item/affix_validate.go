package item

import (
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// validateAffixes checks the affix library, AFFIX-ROLL-V1 tables, aptitude
// bands and exclusions (06_data/04 §6.2, §6.3).
func (p Params) validateAffixes() error {
	if p.Roll.Version == "" || !p.AffixRounding.Valid() || len(p.TierCost) == 0 {
		return invalid("roll version, affix rounding or tier costs missing")
	}
	seen := map[build.AffixID]AffixRow{}
	for _, a := range p.Affixes {
		if a.Special && a.Affix != "" {
			if _, dup := seen[a.Affix]; dup {
				return invalid("affix %q duplicated", a.Affix)
			}
			seen[a.Affix] = a
			continue
		}
		if a.Affix == "" || a.Stat == "" || a.CostCoef <= 0 || len(a.Tiers) != len(p.TierCost) {
			return invalid("affix %q incomplete", a.Affix)
		}
		if _, dup := seen[a.Affix]; dup {
			return invalid("affix %q duplicated", a.Affix)
		}
		if a.Axis != AxisNone && a.Axis != AxisAttack && a.Axis != AxisHP && a.Axis != AxisDefense {
			return invalid("affix %s axis %q", a.Affix, a.Axis)
		}
		seen[a.Affix] = a
	}
	for slot, pool := range p.Roll.Pools {
		for _, id := range pool {
			a, ok := seen[id]
			if !ok || a.Special || !slices.Contains(a.Slots, slot) {
				return invalid("pool of %s lists %q, not an affix eligible there", slot, id)
			}
		}
	}
	if err := p.validateRollWeights(); err != nil {
		return err
	}
	for _, ex := range p.Exclusions {
		for _, m := range ex.Members {
			if _, ok := seen[m]; !ok || ex.Max < 1 {
				return invalid("exclusion %s member %q", ex.Group, m)
			}
		}
	}
	return p.validateAptitude()
}

func (p Params) validateRollWeights() error {
	for _, q := range p.Qualities {
		if len(p.Roll.Count[q.Grade]) == 0 || len(p.Roll.Tier[q.Grade]) != len(p.TierCost) {
			return invalid("roll weights missing for %s", q.Grade)
		}
	}
	return nil
}

func (p Params) validateAptitude() error {
	if len(p.AptitudeBands) == 0 {
		return invalid("no aptitude bands")
	}
	for i, b := range p.AptitudeBands {
		if b.Min <= 0 || b.Max <= b.Min || (i > 0 && p.AptitudeBands[i-1].Max != b.Min) {
			return invalid("aptitude band %s [%d, %d) not contiguous", b.Band, b.Min, b.Max)
		}
	}
	for id, w := range p.AptitudeSchemes {
		if len(w) != len(p.AptitudeBands) {
			return invalid("aptitude scheme %s has %d weights", id, len(w))
		}
	}
	return nil
}
