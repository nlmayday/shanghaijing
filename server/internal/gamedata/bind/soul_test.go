package bind

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/soul"
)

var soulTestdata = filepath.Join("..", "..", "rules", "soul", "testdata")

// The soul package binds from the formal configuration and agrees with the
// B line's soul.txt and craft.txt (P0-D11, soul).
func TestSoulBindsFromFormalConfig(t *testing.T) {
	b := Bind(formalSnapshot(t))
	if err := b.Err(Soul); err != nil {
		t.Fatalf("soul: %v", err)
	}
	p := b.Soul.Params
	norm := func(s string) string { return configID(s) }
	for _, r := range txtRows(t, filepath.Join(soulTestdata, "soul.txt")) {
		switch r[0] {
		case "compatibility_max":
			if int64(p.CompatibilityMax) != mustInt(t, r[1]) {
				t.Errorf("compatibility max %d, want %s", p.CompatibilityMax, r[1])
			}
		case "grade":
			g := p.Grades[mustInt(t, r[2])-1]
			if string(g.Grade) != r[1] || int64(g.Coefficient) != mustInt(t, r[3]) || g.BudgetIndex != mustInt(t, r[4]) || int64(g.MutationRate) != mustInt(t, r[5]) {
				t.Errorf("grade %+v, want %v", g, r)
			}
		case "band":
			found := false
			for _, bd := range p.Bands {
				if bd.Band == r[1] {
					found = true
					if int64(bd.Min) != mustInt(t, r[2]) || int64(bd.Max) != mustInt(t, r[3]) || int64(bd.Weight) != mustInt(t, r[4]) {
						t.Errorf("band %+v, want %v", bd, r)
					}
				}
			}
			if !found {
				t.Errorf("band %s missing", r[1])
			}
		case "category":
			for _, c := range p.Categories {
				if string(c.Category) == r[1] && (string(c.MaxGrade) != r[2] || c.MutationAllowed != (r[3] == "1")) {
					t.Errorf("category %+v, want %v", c, r)
				}
			}
		case "passive":
			checkPassive(t, p, r, norm)
		case "mutation":
			checkMutation(t, p, r, norm)
		}
	}
	checkSoulCraft(t, p.Craft)
	if p.AbilityRounding.String() != "floor" || p.PassiveRounding.String() != "floor" {
		t.Errorf("rounding %v %v", p.AbilityRounding, p.PassiveRounding)
	}
}

func checkPassive(t *testing.T, p soul.Params, r []string, norm func(string) string) {
	t.Helper()
	for _, ps := range p.Passives {
		if norm(string(ps.Passive)) != norm(r[1]) {
			continue
		}
		if string(ps.Basis) != r[2] || int64(ps.PerPoint) != mustInt(t, r[3]) || string(ps.Stats[0]) != strings.Split(r[5], ",")[0] {
			t.Errorf("passive %+v, want %v", ps, r)
		}
		return
	}
	t.Errorf("passive %s missing", r[1])
}

func checkMutation(t *testing.T, p soul.Params, r []string, norm func(string) string) {
	t.Helper()
	for _, m := range p.Mutations {
		if norm(string(m.Mutation)) != norm(r[1]) {
			continue
		}
		if int64(m.ICD) != mustInt(t, r[3]) || (r[5] != "-") != (len(m.ExclusiveWith) > 0) {
			t.Errorf("mutation %+v, want %v", m, r)
		}
		return
	}
	t.Errorf("mutation %s missing", r[1])
}

func checkSoulCraft(t *testing.T, c soul.CraftParams) {
	t.Helper()
	kv := map[string][]string{}
	for _, r := range txtRows(t, filepath.Join(soulTestdata, "craft.txt")) {
		kv[r[0]+" "+r[1]] = r
		kv[r[0]] = r
	}
	if int64(c.WashMaxCount) != mustInt(t, kv["wash_max_count"][1]) || c.WashStoneBase != mustInt(t, kv["wash_stone_base"][1]) {
		t.Errorf("wash %d %d", c.WashMaxCount, c.WashStoneBase)
	}
	for _, g := range []build.Grade{"fan", "ling", "bao", "xian", "shen"} {
		if c.SalvageFragments[g] != mustInt(t, kv["salvage "+string(g)][2]) || c.Repair.Fragments[g] != mustInt(t, kv["repair_fragment "+string(g)][2]) {
			t.Errorf("fragments of %s: salvage %d repair %d", g, c.SalvageFragments[g], c.Repair.Fragments[g])
		}
		// Per-grade repair stone base (DEC-2026-112): only grades listed in
		// the fixture override the shared base.
		got, ok := c.Repair.StoneBaseByGrade[g]
		if w := kv["repair_stone_base_grade "+string(g)]; (w != nil) != ok || (ok && got != mustInt(t, w[2])) {
			t.Errorf("repair stone base of %s: %d (set %v), fixture %v", g, got, ok, w)
		}
	}
	if int64(c.StablePassiveScale) != mustInt(t, kv["stable_passive_scale_bps"][1]) || configID(string(c.StableMutation)) != kv["stable_mutation"][1] {
		t.Errorf("stable %s %d", c.StableMutation, c.StablePassiveScale)
	}
	if int64(c.Repair.PointsPerUnit) != mustInt(t, kv["repair_points_per_unit"][1]) || c.Repair.StoneBase != mustInt(t, kv["repair_stone_base"][1]) ||
		int64(c.Repair.ExpectedLossCapRatio) != mustInt(t, kv["repair_expected_loss_cap_ratio_bps"][1]) || c.NatalReselectBase != mustInt(t, kv["natal_reselect_base"][1]) {
		t.Errorf("repair %+v natal %d", c.Repair, c.NatalReselectBase)
	}
	if c.FeeRounding.String() != kv["fee_rounding"][1] || c.FuseMeanRounding.String() != kv["fuse_mean_rounding"][1] {
		t.Errorf("rounding %v %v", c.FeeRounding, c.FuseMeanRounding)
	}
	for _, f := range c.Fuse {
		w := kv["fuse "+string(f.From)]
		if w == nil || string(f.To) != w[2] || int64(f.ParentCount) != mustInt(t, w[3]) || f.Essence != mustInt(t, w[4]) || f.StoneBase != mustInt(t, w[5]) {
			t.Errorf("fuse %+v, want %v", f, w)
		}
	}
	if c.DeathLoss["TIAN"] != int(mustInt(t, kv["death_loss TIAN"][2])) {
		t.Errorf("death loss %v", c.DeathLoss)
	}
}
