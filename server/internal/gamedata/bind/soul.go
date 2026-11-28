package bind

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/soul"
)

// soulPerPointScale is the x-scale of soul passive value_per_point_fp
// (1000000 = 1); the formula library uses the 10000 scale.
const soulPerPointScale = 1_000_000

// stableHandler is the handler of the mutation that keeps passives while
// silent (守元, 02_requirements/08 §9.2); its coefficient is the kept share.
const stableHandler = "silent-passive-keep"

// Source categories whose instances are bound: natal souls are permanent
// (natal_rules.binding) and fused souls take result_binding.
const bindingBound = "BOUND"

func bindSoul(c *bctx) (soul.Params, error) {
	q, err := oneRow(c.src, "soul/soul_quality_rules")
	if err != nil {
		return soul.Params{}, err
	}
	p := soul.Params{FormulaVersion: tableVersion(c.src, "soul/soul_quality_rules")}
	if p.AbilityRounding, err = roundingOf(q, "ability_value_formula"); err != nil {
		return p, err
	}
	if p.PassiveRounding, err = roundingOf(q, "passive_budget_formula"); err != nil {
		return p, err
	}
	rates := asMap(q["mutation_rate_bps"])
	for i, g := range asList(q["grades"]) {
		m := asMap(g)
		id := asString(m["quality_id"])
		rate, _ := rates[id].(int64)
		p.Grades = append(p.Grades, soul.GradeRow{Grade: build.Grade(id), Order: i + 1, Coefficient: num.RatioFP(intOf(m, "grade_coefficient_fp")),
			BudgetIndex: intOf(m, "passive_budget_index"), MutationRate: num.BPS(rate)})
	}
	for _, b := range asList(q["aptitude_bands"]) {
		m := asMap(b)
		p.Bands = append(p.Bands, soul.BandRow{Band: asString(m["band_id"]), Min: num.BPS(intOf(m, "min_bps")), Max: num.BPS(intOf(m, "max_bps")), Weight: uint64(intOf(m, "weight"))})
	}
	if err := bindSoulCategories(c, q, &p); err != nil {
		return p, err
	}
	for _, row := range rowsByInt(c.src, "realm/realms", "realm_order") {
		rad, err := radicandOf(intOf(row, "r_ratio_fp"))
		if err != nil {
			return p, err
		}
		p.Realms = append(p.Realms, soul.RealmRow{Realm: build.RealmID(asString(row["realm_id"])), Order: int(intOf(row, "realm_order")), Radicand: rad})
	}
	if err := bindSpecies(c, &p); err != nil {
		return p, err
	}
	if err := bindPassives(c, q, &p); err != nil {
		return p, err
	}
	if p.Craft, err = bindSoulCraft(c, &p); err != nil {
		return p, err
	}
	return p, nil
}

func roundingOf(row map[string]any, field string) (num.Rounding, error) {
	m := asMap(row[field])
	r, err := num.ParseRounding(lowerRounding(asString(m["rounding"])))
	if err != nil {
		return 0, fmt.Errorf("%s.rounding: %w", field, err)
	}
	return r, nil
}

func bindSoulCategories(c *bctx, q map[string]any, p *soul.Params) error {
	noMut := stringsOf(q["no_mutation_source_categories"])
	bound := map[string]bool{}
	if natal := c.src.ActiveRows("soul/natal_rules"); len(natal) > 0 && asString(natal[0]["binding"]) != "" {
		bound[string(soul.CategoryNatal)] = true
	}
	for _, f := range c.src.ActiveRows("soul/soul_craft_rules") {
		if asString(f["result_binding"]) == bindingBound {
			bound[string(soul.CategoryFused)] = true
		}
	}
	maxQ := asMap(q["max_quality_by_source_category"])
	for _, cat := range []soul.SourceCategory{soul.CategoryNatal, soul.CategoryWild, soul.CategoryGuild, soul.CategoryRanger, soul.CategoryFused} {
		g := asString(maxQ[string(cat)])
		if g == "" {
			return fmt.Errorf("soul/soul_quality_rules: no max quality for %s", cat)
		}
		p.Categories = append(p.Categories, soul.CategoryRule{Category: cat, MaxGrade: build.Grade(g),
			MutationAllowed: !slices.Contains(noMut, string(cat)), Bound: bound[string(cat)]})
	}
	c.gap("宗门魂、游侠魂的绑定状态没有配置字段，按不绑定处理")
	// A request without a category falls back by source type: drops are
	// wild, fusion products are fused (02_requirements/08 §2).
	p.CategoryByType = map[build.SourceType]soul.SourceCategory{"DROP": soul.CategoryWild, "FUSE": soul.CategoryFused}
	return nil
}

func bindSpecies(c *bctx, p *soul.Params) error {
	skills := map[string]map[string]any{}
	for _, s := range c.src.ActiveRows("skill/skills") {
		skills[asString(s["id"])] = s
	}
	for _, s := range c.src.ActiveRows("soul/soul_species") {
		sk := skills[asString(s["active_skill_id"])]
		if sk == nil {
			return fmt.Errorf("soul/soul_species %s: ability %s not in skill/skills", asString(s["id"]), asString(s["active_skill_id"]))
		}
		k, err := contractOf(sk, nil)
		if err != nil {
			return fmt.Errorf("skill/skills %s: %w", asString(sk["id"]), err)
		}
		p.Species = append(p.Species, soul.SpeciesRow{Species: build.SpeciesID(asString(s["id"])), Skill: k,
			NatalSelectable: s["natal_selectable"] == true, Scaling: soul.ScalingTarget(asString(s["scaling_target"]))})
	}
	c.gap("神通数值分量（系数、护盾、位移、持续等）没有配置字段：SpeciesRow.Values 为空")
	return nil
}

func bindPassives(c *bctx, q map[string]any, p *soul.Params) error {
	for _, raw := range asList(q["passive_affixes"]) {
		m := asMap(raw)
		per := intOf(m, "value_per_point_fp")
		if per*num.RatioScale%soulPerPointScale != 0 {
			return fmt.Errorf("soul passive %s: value_per_point_fp %d not exact at scale %d", asString(m["passive_id"]), per, num.RatioScale)
		}
		row := soul.PassiveRow{Passive: build.PassiveID(configKey(asString(m["passive_id"]))), Basis: soul.ScaleBasis(asString(m["scale_basis"])),
			PerPoint: num.RatioFP(per * num.RatioScale / soulPerPointScale)}
		for _, s := range append(stringsOf(m["stat_ids"]), asString(m["stat_id"])) {
			if s != "" {
				row.Stats = append(row.Stats, attr.StatID(s))
			}
		}
		for _, s := range asList(m["allowed_species_ids"]) {
			row.Species = append(row.Species, build.SpeciesID(asString(s)))
		}
		p.Passives = append(p.Passives, row)
	}
	c.gap("兽魂被动没有条件字段（如 SOUL_PVE 只对凶兽）：按无条件绑定")
	for _, raw := range asList(q["mutations"]) {
		m := asMap(raw)
		row := soul.MutationRow{Mutation: build.MutationID(asString(m["mutation_id"])), ICD: num.Millis(intOf(m, "icd_ms"))}
		if effs := stringsOf(m["apply_effect_ids"]); len(effs) > 0 {
			row.EffectID = effs[0]
		}
		for _, s := range asList(m["allowed_species_ids"]) {
			row.Species = append(row.Species, build.SpeciesID(asString(s)))
		}
		for _, x := range asList(m["exclusive_with_ids"]) {
			row.ExclusiveWith = append(row.ExclusiveWith, build.MutationID(asString(x)))
		}
		p.Mutations = append(p.Mutations, row)
	}
	// Exclusions are declared on one side; the library wants them symmetric.
	for i, m := range p.Mutations {
		for _, x := range m.ExclusiveWith {
			for j := range p.Mutations {
				if p.Mutations[j].Mutation == x && !slices.Contains(p.Mutations[j].ExclusiveWith, m.Mutation) {
					p.Mutations[j].ExclusiveWith = append(p.Mutations[j].ExclusiveWith, p.Mutations[i].Mutation)
				}
			}
		}
	}
	return nil
}
