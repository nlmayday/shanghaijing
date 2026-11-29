package bind

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/soul"
)

func bindSoulCraft(c *bctx, p *soul.Params) (soul.CraftParams, error) {
	var cp soul.CraftParams
	res := Resolver{Src: c.src}
	r := rowReader{res: res, row: map[string]any{}}
	for _, f := range c.src.ActiveRows("soul/soul_craft_rules") {
		fr := rowReader{res: res, row: f}
		apt := asMap(f["aptitude"])
		rule := soul.FuseRule{From: build.Grade(asString(f["from_quality_id"])), To: build.Grade(asString(f["to_quality_id"])),
			ParentCount: int(intOf(f, "parent_count")), Essence: intOf(f, "essence_cost_amount"),
			StoneBase: fr.ref("spirit_stone_cost", "base"),
			JitterMin: num.BPS(intOf(apt, "jitter_min_bps")), JitterMax: num.BPS(intOf(apt, "jitter_max_bps"))}
		for _, cat := range asList(f["parent_source_categories"]) {
			rule.ParentCategories = append(rule.ParentCategories, soul.SourceCategory(asString(cat)))
		}
		if fr.err != nil {
			return cp, fr.err
		}
		cp.Fuse = append(cp.Fuse, rule)
	}
	wash, err := oneRow(c.src, "soul/soul_wash_rules")
	if err != nil {
		return cp, err
	}
	wr := rowReader{res: res, row: wash}
	for _, g := range asList(wr.value(wr.refStr("eligible_quality_ref"))) {
		cp.WashGrades = append(cp.WashGrades, build.Grade(asString(g)))
	}
	cp.WashMaxCount = int(wr.ref("max_wash_count_ref"))
	cp.WashStoneBase = wr.ref("spirit_stone_cost", "base_ref")
	fragRef := wr.refStr("fragment_cost_ref")
	cp.WashFragments = gradeAmounts(wr.value(fragRef))
	cp.SalvageFragments = gradeAmounts(wr.value(wr.sibling(fragRef, "salvage_fragments")))
	if wr.err != nil {
		return cp, wr.err
	}
	if err := bindAffinity(c, p, &cp); err != nil {
		return cp, err
	}
	if err := bindRepair(c, &cp); err != nil {
		return cp, err
	}
	if err := bindNatal(c, &cp); err != nil {
		return cp, err
	}
	// Both fees are ceil(base × r) and the fusion mean floors (DEC-2026-078);
	// the repair row declares the fee rounding.
	cp.FuseMeanRounding = num.Floor
	return cp, r.err
}

func gradeAmounts(v any) map[build.Grade]int64 {
	out := map[build.Grade]int64{}
	for k, x := range asMap(v) {
		n, _ := x.(int64)
		out[build.Grade(k)] = n
	}
	return out
}

func bindAffinity(c *bctx, p *soul.Params, cp *soul.CraftParams) error {
	a, err := oneRow(c.src, "soul/soul_affinity_rules")
	if err != nil {
		return err
	}
	for _, raw := range asList(a["tiers"]) {
		t := asMap(raw)
		tier := soul.AffinityTier{Min: int(intOf(t, "min")), Max: int(intOf(t, "max")), State: asString(t["state_id"]),
			PassiveScale: num.BPS(intOf(t, "passive_scale_bps")), ActiveEnabled: t["active_enabled"] == true}
		cp.Affinity = append(cp.Affinity, tier)
		p.CompatibilityMax = max(p.CompatibilityMax, tier.Max)
	}
	for _, cat := range asList(a["applies_to_source_categories"]) {
		cp.AffinityCategories = append(cp.AffinityCategories, soul.SourceCategory(asString(cat)))
	}
	cp.DeathLoss = map[string]int{}
	for _, raw := range asList(a["death_loss"]) {
		d := asMap(raw)
		cp.DeathLoss[asString(d["risk_tier"])] = int(intOf(d, "loss"))
	}
	effects := map[string]map[string]any{}
	for _, e := range c.src.ActiveRows("skill/effects") {
		effects[asString(e["id"])] = e
	}
	for _, m := range p.Mutations {
		if e := effects[m.EffectID]; e != nil && sameID(asString(e["handler_id"]), stableHandler) {
			cp.StableMutation = m.Mutation
			cp.StablePassiveScale = num.BPS(intOf(e, "coefficient_fp"))
		}
	}
	if cp.StableMutation == "" {
		return fmt.Errorf("soul/soul_quality_rules: no mutation with handler %s", stableHandler)
	}
	return nil
}

func bindRepair(c *bctx, cp *soul.CraftParams) error {
	row, err := oneRow(c.src, "soul/soul_repair_rules")
	if err != nil {
		return err
	}
	r := rowReader{res: Resolver{Src: c.src}, row: row}
	unitRef := r.refStr("points_per_unit")
	cp.Repair = soul.RepairParams{
		PointsPerUnit:        int(r.intRef(unitRef)),
		StoneBase:            r.intRef(r.sibling(unitRef, "spirit_stone_base")),
		Cap:                  int(r.intRef(r.refStr("affinity_cap"))),
		ExpectedLossCapRatio: num.BPS(r.intRef(r.refStr("expected_loss_cap_ratio"))),
		Fragments:            map[build.Grade]int64{},
	}
	for g, ref := range asMap(row["quality_fragment_cost"]) {
		cp.Repair.Fragments[build.Grade(g)] = r.intRef(asString(ref))
	}
	if over := asMap(row["quality_spirit_stone_base"]); len(over) > 0 {
		cp.Repair.StoneBaseByGrade = map[build.Grade]int64{}
		for g, ref := range over {
			cp.Repair.StoneBaseByGrade[build.Grade(g)] = r.intRef(asString(ref))
		}
	}
	mode, err := roundingOf(row, "spirit_formula_ref")
	if err != nil {
		return err
	}
	cp.FeeRounding = mode
	return r.err
}

func bindNatal(c *bctx, cp *soul.CraftParams) error {
	row, err := oneRow(c.src, "soul/natal_rules")
	if err != nil {
		return err
	}
	cp.NatalGrades = map[build.RealmID]build.Grade{}
	for _, raw := range asList(row["grade_by_realm"]) {
		g := asMap(raw)
		cp.NatalGrades[build.RealmID(asString(g["realm_id"]))] = build.Grade(asString(g["quality_id"]))
	}
	r := rowReader{res: Resolver{Src: c.src}, row: row}
	cp.NatalReselectBase = r.ref("reselect", "fee", "base")
	return r.err
}
