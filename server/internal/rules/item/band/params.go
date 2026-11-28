package band

import (
	"errors"
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// ErrInvalidParams marks a parameter set that fails Validate.
var ErrInvalidParams = errors.New("band: invalid params")

// ErrUnknown marks a manual, band or realm missing from Params.
var ErrUnknown = errors.New("band: unknown id")

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidParams, fmt.Sprintf(format, a...))
}

// LayerMode says which equipment realms a band accepts.
type LayerMode string

// Equipment layer modes (02_requirements/23 §2, §3; DEC-2026-013).
const (
	LayerSame LayerMode = "same" // the character's current realm
	LayerFrom LayerMode = "from" // Realm or later, not above the character's realm
	LayerAt   LayerMode = "at"   // exactly Realm
)

// EquipLayer is a band's equipment realm rule.
type EquipLayer struct {
	Mode  LayerMode
	Realm build.RealmID
}

// GradeCount asks for Count items (or souls) of Grade or better.
type GradeCount struct {
	Grade build.Grade
	Count int
}

// SetCombo is one accepted combination of active set thresholds, highest
// first: {6}, {4, 3}, {4, 2}.
type SetCombo []int

// BandRule is one build_band row: the hard conditions of a band
// (02_requirements/23 §3). Zero values mean "no requirement".
type BandRule struct {
	Band           build.Band
	MinRealm       build.RealmID
	Equip          EquipLayer
	GradeSlots     GradeCount
	Enhance        int
	Qualified      int
	KeyApt         num.BPS
	OtherApt       num.BPS
	SetCombos      []SetCombo
	MinSetPieces   int // real set pieces among those counted for SetCombos (DEC-2026-095)
	Souls          int
	SoulStages     []SoulStage // realm-staged Souls (DEC-2026-100); empty = Souls everywhere
	SoulGrade      GradeCount
	WildGrade      GradeCount
	DistinctActive bool
	Natal          bool
}

// SoulStage sets a band's equipped soul count (natal counted) from a realm
// on, until the next stage's realm: build_band soul_requirement.realm_stages
// (DEC-2026-100: G1 asks only the natal soul in lianqi and zhuji).
type SoulStage struct {
	From  build.RealmID
	Souls int
}

// StagedSouls is the equipped soul count a band asks of a character at
// realm: the last stage whose From is not above realm, else base. order is
// the realm order; band.Judge and the sim soul model both call it.
func StagedSouls(order []build.RealmID, base int, stages []SoulStage, realm build.RealmID) int {
	at := slices.Index(order, realm)
	out := base
	for _, s := range stages {
		if from := slices.Index(order, s.From); from >= 0 && from <= at {
			out = s.Souls
		}
	}
	return out
}

// ValidateStages checks that stage realms are known and strictly ascending.
func ValidateStages(order []build.RealmID, stages []SoulStage) error {
	last := -1
	for _, s := range stages {
		o := slices.Index(order, s.From)
		if o <= last {
			return invalid("soul stage %q unknown or out of order", s.From)
		}
		last = o
	}
	return nil
}

// Role selects the ruler affix list (02_requirements/23 §6).
type Role string

// Affix roles.
const (
	RoleOutput   Role = "OUTPUT"    // output and kiting manuals
	RoleTankHeal Role = "TANK_HEAL" // tank and healer manuals
)

// AffixCount is Count copies of one affix family.
type AffixCount struct {
	Affix build.AffixID
	Count int
}

// RulerSpec is the ruler build of each band (02_requirements/23 §6).
type RulerSpec struct {
	Grade    map[build.Band]build.Grade
	KeyApt   map[build.Band]num.BPS
	OtherApt map[build.Band]num.BPS
	Enhance  map[build.Band]int
	Tier     map[build.Band]int
	Affixes  map[Role]map[build.Band][]AffixCount
}

// SetPieces puts one set on the listed slots.
type SetPieces struct {
	Set   build.SetID
	Slots []build.SlotID
}

// RulerSoul is one soul of a ruler build.
type RulerSoul struct {
	Species    build.SpeciesID
	Skill      build.SkillID
	Grade      build.Grade
	SourceType build.SourceType
}

// ManualRuler is a manual's build_recommendation (02_requirements/23 §5).
type ManualRuler struct {
	Manual build.ManualID
	Class  build.ClassID
	Role   Role
	Skills []build.SkillID
	Sets   map[build.Band][]SetPieces
	Souls  map[build.Band][]RulerSoul
}

// Params are the band parameters: the builds/ tables of CFG-COMBAT
// (DEC-2026-041) plus the item parameters the judgement reads.
type Params struct {
	FormulaVersion string
	Item           item.Params
	RealmOrder     []build.RealmID
	KeySlots       []build.SlotID
	EnhanceBonus   []num.BPS                   // cumulative base bonus per level, from forge.EnhanceBonus
	SoulCategory   map[build.SourceType]string // source_type → soul source category (NATAL, WILD, …)
	Bands          []BandRule                  // G0..G3 in order
	Qualified      map[build.ManualID][]build.AffixID
	Ruler          RulerSpec
	Manuals        []ManualRuler
}

// Soul source categories the judgement reads.
const (
	CategoryNatal = "NATAL"
	CategoryWild  = "WILD"
)

// Validate checks the parameters.
func (p Params) Validate() error {
	if p.FormulaVersion == "" || len(p.RealmOrder) == 0 || len(p.KeySlots) == 0 || len(p.EnhanceBonus) == 0 {
		return invalid("formula version, realm order, key slots or enhance bonus missing")
	}
	if err := p.Item.Validate(); err != nil {
		return fmt.Errorf("band: item params: %w", err)
	}
	for i, b := range p.Bands {
		if b.Band != build.AllBands()[i] {
			return invalid("band %d is %q", i, b.Band)
		}
		if err := ValidateStages(p.RealmOrder, b.SoulStages); err != nil {
			return fmt.Errorf("band %s: %w", b.Band, err)
		}
		for _, r := range []build.RealmID{b.MinRealm, b.Equip.Realm} {
			if r != "" && p.realmOrder(r) < 0 {
				return invalid("band %s realm %q", b.Band, r)
			}
		}
	}
	if len(p.Bands) != len(build.AllBands()) {
		return invalid("%d band rules", len(p.Bands))
	}
	for _, m := range p.Manuals {
		if _, ok := p.Qualified[m.Manual]; !ok {
			return invalid("manual %s has no qualified affix list", m.Manual)
		}
	}
	return nil
}

func (p Params) realmOrder(r build.RealmID) int { return slices.Index(p.RealmOrder, r) }

func (p Params) manual(id build.ManualID) (ManualRuler, error) {
	for _, m := range p.Manuals {
		if m.Manual == id {
			return m, nil
		}
	}
	return ManualRuler{}, fmt.Errorf("%w: manual %q", ErrUnknown, id)
}

func (p Params) gradeOrder(g build.Grade) int {
	for _, q := range p.Item.Qualities {
		if q.Grade == g {
			return q.Order
		}
	}
	return -1
}
