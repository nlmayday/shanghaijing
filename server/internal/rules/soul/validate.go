package soul

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Validate checks the parameters (06_data/04 §7 blocking checks that are
// formula-side: contiguous aptitude bands, legal passive and mutation species,
// symmetric mutation exclusions, category maxima).
func (p Params) Validate() error {
	if p.FormulaVersion == "" || !p.AbilityRounding.Valid() || !p.PassiveRounding.Valid() || p.CompatibilityMax <= 0 {
		return invalid("formula version, rounding or compatibility missing")
	}
	checks := []func() error{p.validateGrades, p.validateBands, p.validateSpecies, p.validatePools, p.validateCategories, p.validateCraft}
	for _, c := range checks {
		if err := c(); err != nil {
			return err
		}
	}
	return nil
}

func (p Params) validateGrades() error {
	if len(p.Grades) == 0 {
		return invalid("no grades")
	}
	for i, g := range p.Grades {
		if g.Grade == "" || g.Order != i+1 || g.Coefficient <= 0 || g.BudgetIndex <= 0 || !g.MutationRate.IsProbability() {
			return invalid("grade %q row %d", g.Grade, i)
		}
	}
	for i, r := range p.Realms {
		if r.Realm == "" || r.Order != i+1 || !r.Radicand.Valid() {
			return invalid("realm %q row %d", r.Realm, i)
		}
	}
	return nil
}

func (p Params) validateBands() error {
	if len(p.Bands) == 0 {
		return invalid("no aptitude bands")
	}
	for i, b := range p.Bands {
		if b.Band == "" || b.Weight == 0 || b.Min <= 0 || b.Max <= b.Min {
			return invalid("aptitude band %q", b.Band)
		}
		if i > 0 && b.Min != p.Bands[i-1].Max {
			return invalid("aptitude band %q does not start where %q ends", b.Band, p.Bands[i-1].Band)
		}
	}
	return nil
}

func (p Params) validateSpecies() error {
	seen := map[build.SpeciesID]bool{}
	for _, s := range p.Species {
		if s.Species == "" || seen[s.Species] || s.Skill.SkillID == "" {
			return invalid("species %q empty, duplicated or without ability", s.Species)
		}
		seen[s.Species] = true
		switch s.Scaling {
		case ScaleDamage, ScaleShield, ScaleNone:
		default:
			return invalid("species %s scaling %q", s.Species, s.Scaling)
		}
	}
	return nil
}

func (p Params) validatePools() error {
	known := func(ids []build.SpeciesID) bool {
		for _, id := range ids {
			if _, err := p.species(id); err != nil {
				return false
			}
		}
		return true
	}
	for _, ps := range p.Passives {
		if ps.Passive == "" || len(ps.Stats) == 0 || ps.PerPoint <= 0 || !known(ps.Species) {
			return invalid("passive %q", ps.Passive)
		}
	}
	for _, sp := range p.Species {
		if len(p.allowedPassives(sp.Species)) == 0 {
			return invalid("species %s has no legal passive", sp.Species)
		}
	}
	for _, m := range p.Mutations {
		if m.Mutation == "" || m.EffectID == "" || m.ICD < 0 || !known(m.Species) {
			return invalid("mutation %q", m.Mutation)
		}
		for _, x := range m.ExclusiveWith {
			other, err := p.mutation(x)
			if err != nil || !slices.Contains(other.ExclusiveWith, m.Mutation) {
				return invalid("mutation %s exclusion with %s is not symmetric", m.Mutation, x)
			}
		}
	}
	return nil
}

func (p Params) validateCategories() error {
	for _, c := range p.Categories {
		if _, err := p.grade(c.MaxGrade); err != nil {
			return invalid("category %s max grade: %v", c.Category, err)
		}
	}
	for t, c := range p.CategoryByType {
		if _, err := p.category(c); err != nil {
			return invalid("source type %s maps to %v", t, err)
		}
	}
	return nil
}

func (p Params) species(id build.SpeciesID) (SpeciesRow, error) {
	for _, s := range p.Species {
		if s.Species == id {
			return s, nil
		}
	}
	return SpeciesRow{}, fmt.Errorf("%w: species %q", ErrUnknown, id)
}

func (p Params) grade(id build.Grade) (GradeRow, error) {
	for _, g := range p.Grades {
		if g.Grade == id {
			return g, nil
		}
	}
	return GradeRow{}, fmt.Errorf("%w: grade %q", ErrUnknown, id)
}

func (p Params) category(id SourceCategory) (CategoryRule, error) {
	for _, c := range p.Categories {
		if c.Category == id {
			return c, nil
		}
	}
	return CategoryRule{}, fmt.Errorf("%w: source category %q", ErrUnknown, id)
}

func (p Params) realm(id build.RealmID) (RealmRow, error) {
	for _, r := range p.Realms {
		if r.Realm == id {
			return r, nil
		}
	}
	return RealmRow{}, fmt.Errorf("%w: realm %q", ErrUnknown, id)
}

func (p Params) passive(id build.PassiveID) (PassiveRow, error) {
	for _, ps := range p.Passives {
		if ps.Passive == id {
			return ps, nil
		}
	}
	return PassiveRow{}, fmt.Errorf("%w: passive %q", ErrUnknown, id)
}

func (p Params) mutation(id build.MutationID) (MutationRow, error) {
	for _, m := range p.Mutations {
		if m.Mutation == id {
			return m, nil
		}
	}
	return MutationRow{}, fmt.Errorf("%w: mutation %q", ErrUnknown, id)
}

func allows(species []build.SpeciesID, sp build.SpeciesID) bool {
	return len(species) == 0 || slices.Contains(species, sp)
}

func (p Params) allowedPassives(sp build.SpeciesID) []PassiveRow {
	var out []PassiveRow
	for _, ps := range p.Passives {
		if allows(ps.Species, sp) {
			out = append(out, ps)
		}
	}
	return out
}

func (p Params) allowedMutations(sp build.SpeciesID) []MutationRow {
	var out []MutationRow
	for _, m := range p.Mutations {
		if allows(m.Species, sp) {
			out = append(out, m)
		}
	}
	return out
}

// AptitudeBandOf returns the band an aptitude falls in.
func AptitudeBandOf(p Params, a num.BPS) (string, error) {
	for i, b := range p.Bands {
		if a >= b.Min && (a < b.Max || (i == len(p.Bands)-1 && a == b.Max)) {
			return b.Band, nil
		}
	}
	return "", fmt.Errorf("%w: aptitude %d outside every band", ErrBadInput, a)
}

// validateCraft is filled in by P0-B11.
func (p Params) validateCraft() error { return nil }
