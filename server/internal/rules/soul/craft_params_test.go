package soul

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

func categories(s string) []SourceCategory {
	var out []SourceCategory
	for _, x := range list(s) {
		out = append(out, SourceCategory(x))
	}
	return out
}

func grades(s string) []build.Grade {
	var out []build.Grade
	for _, x := range list(s) {
		out = append(out, build.Grade(x))
	}
	return out
}

// loadCraft reads testdata/craft.txt into p.Craft.
func loadCraft(t testing.TB, p *Params) {
	t.Helper()
	c := CraftParams{WashFragments: map[build.Grade]int64{}, SalvageFragments: map[build.Grade]int64{},
		DeathLoss: map[string]int{}, NatalGrades: map[build.RealmID]build.Grade{},
		Repair: RepairParams{Fragments: map[build.Grade]int64{}, StoneBaseByGrade: map[build.Grade]int64{}}}
	for _, r := range readRows(t, "testdata/craft.txt") {
		v := func(i int) int64 { return atoi(t, r[i]) }
		switch r[0] {
		case "fuse":
			c.Fuse = append(c.Fuse, FuseRule{From: build.Grade(r[1]), To: build.Grade(r[2]), ParentCount: int(v(3)),
				Essence: v(4), StoneBase: v(5), JitterMin: num.BPS(v(6)), JitterMax: num.BPS(v(7)), ParentCategories: categories(r[8])})
		case "wash_grades":
			c.WashGrades = grades(r[1])
		case "wash_max_count":
			c.WashMaxCount = int(v(1))
		case "wash_stone_base":
			c.WashStoneBase = v(1)
		case "wash_fragment":
			c.WashFragments[build.Grade(r[1])] = v(2)
		case "salvage":
			c.SalvageFragments[build.Grade(r[1])] = v(2)
		case "affinity":
			c.Affinity = append(c.Affinity, AffinityTier{Min: int(v(1)), Max: int(v(2)), State: r[3],
				PassiveScale: num.BPS(v(4)), ActiveEnabled: r[5] == "1"})
		case "affinity_categories":
			c.AffinityCategories = categories(r[1])
		case "stable_mutation":
			c.StableMutation = build.MutationID(r[1])
		case "stable_passive_scale_bps":
			c.StablePassiveScale = num.BPS(v(1))
		case "death_loss":
			c.DeathLoss[r[1]] = int(v(2))
		case "repair_points_per_unit":
			c.Repair.PointsPerUnit = int(v(1))
		case "repair_stone_base":
			c.Repair.StoneBase = v(1)
		case "repair_stone_base_grade":
			c.Repair.StoneBaseByGrade[build.Grade(r[1])] = v(2)
		case "repair_affinity_cap":
			c.Repair.Cap = int(v(1))
		case "repair_expected_loss_cap_ratio_bps":
			c.Repair.ExpectedLossCapRatio = num.BPS(v(1))
		case "repair_fragment":
			c.Repair.Fragments[build.Grade(r[1])] = v(2)
		case "natal_grade":
			c.NatalGrades[build.RealmID(r[1])] = build.Grade(r[2])
		case "natal_reselect_base":
			c.NatalReselectBase = v(1)
		case "fee_rounding":
			c.FeeRounding = mustRounding(t, r[1])
		case "fuse_mean_rounding":
			c.FuseMeanRounding = mustRounding(t, r[1])
		default:
			t.Fatalf("craft.txt: unknown row %v", r)
		}
	}
	p.Craft = c
}

// capInputs reads testdata/repair_cap.txt.
func capInputs(t testing.TB) (RepairCapInput, map[build.Grade]string) {
	t.Helper()
	in := RepairCapInput{Valuation: map[build.Grade]int64{}, DropRate: map[string]num.BPS{}}
	bound := map[build.Grade]string{}
	for _, r := range readRows(t, "testdata/repair_cap.txt") {
		switch r[0] {
		case "valuation":
			in.Valuation[build.Grade(r[1])] = atoi(t, r[2])
		case "drop":
			in.DropRate[r[1]] = num.BPS(atoi(t, r[2]))
		case "fragment_value":
			in.FragmentValue = atoi(t, r[1])
		case "bound_tier":
			bound[build.Grade(r[1])] = r[2]
		}
	}
	return in, bound
}
