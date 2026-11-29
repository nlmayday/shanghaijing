package soul

import (
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// FuseRule is one soul_craft_rules row (06_data/04 §7).
type FuseRule struct {
	From, To         build.Grade
	ParentCount      int
	Essence          int64 // essence_cost_amount
	StoneBase        int64 // spirit_stone_cost.base, × r_soul of the highest parent
	JitterMin        num.BPS
	JitterMax        num.BPS
	ParentCategories []SourceCategory
}

// AffinityTier is one soul_affinity_rules.tiers entry.
type AffinityTier struct {
	Min, Max      int
	State         string
	PassiveScale  num.BPS
	ActiveEnabled bool
}

// RepairParams is SOUL-REPAIR-V1 (02_requirements/24 §5).
type RepairParams struct {
	PointsPerUnit int
	StoneBase     int64 // per unit, × r_soul
	// StoneBaseByGrade overrides StoneBase for the listed grades (凡品 24,
	// DEC-2026-112); grades not listed use StoneBase.
	StoneBaseByGrade     map[build.Grade]int64
	Cap                  int // affinity_cap
	ExpectedLossCapRatio num.BPS
	Fragments            map[build.Grade]int64 // quality_fragment_cost per unit
}

// CraftParams are the fusion, wash, salvage, affinity, repair and natal rules.
type CraftParams struct {
	Fuse               []FuseRule
	WashGrades         []build.Grade
	WashMaxCount       int
	WashStoneBase      int64
	WashFragments      map[build.Grade]int64
	SalvageFragments   map[build.Grade]int64
	Affinity           []AffinityTier
	AffinityCategories []SourceCategory
	StableMutation     build.MutationID // 守元
	StablePassiveScale num.BPS
	DeathLoss          map[string]int // by risk tier
	Repair             RepairParams
	NatalGrades        map[build.RealmID]build.Grade
	NatalReselectBase  int64
	FeeRounding        num.Rounding // spirit stone fees after × r (ceil in the design)
	FuseMeanRounding   num.Rounding // mean of the parent aptitudes (ISS-069)
}

func (p Params) validateCraft() error {
	c := p.Craft
	if !c.FeeRounding.Valid() || !c.FuseMeanRounding.Valid() || c.WashMaxCount < 0 || c.Repair.PointsPerUnit <= 0 || c.Repair.Cap <= 0 {
		return invalid("craft rounding, wash count or repair unit missing")
	}
	for _, f := range p.Craft.Fuse {
		from, err1 := p.grade(f.From)
		to, err2 := p.grade(f.To)
		if err1 != nil || err2 != nil || to.Order != from.Order+1 || f.ParentCount <= 0 || f.JitterMin > f.JitterMax {
			return invalid("fuse rule %s→%s", f.From, f.To)
		}
		for _, cat := range []SourceCategory{CategoryNatal, CategoryGuild, CategoryRanger} {
			if slices.Contains(f.ParentCategories, cat) {
				return invalid("fuse rule %s→%s accepts %s parents", f.From, f.To, cat)
			}
		}
	}
	for i, t := range c.Affinity {
		if t.Min > t.Max || (i > 0 && t.Max != c.Affinity[i-1].Min-1) {
			return invalid("affinity tier %s", t.State)
		}
	}
	for _, g := range p.Grades {
		if _, ok := c.SalvageFragments[g.Grade]; !ok {
			return invalid("salvage fragments for %s missing", g.Grade)
		}
		if _, ok := c.Repair.Fragments[g.Grade]; !ok {
			return invalid("repair fragments for %s missing", g.Grade)
		}
	}
	return nil
}
