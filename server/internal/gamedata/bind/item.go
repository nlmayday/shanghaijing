package bind

import (
	"fmt"
	"sort"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// epuScale is the x-scale of every EPU field (10000 = 1 EPU).
const epuScale = 10000

// Parameter sets of the item binding.
const (
	itemSlotsSet  = "ITEM-SLOTS-V1"
	setEffectsSet = "SET-EFFECTS-V1"
	craftSet      = "PROD-CRAFT-RECIPES-V1"
)

// Aptitude scheme names: natural drops and crafted output (02_requirements/07
// §5, §14.1); the weights come from aptitude_bands.weight and
// PROD-CRAFT-RECIPES-V1/aptitude_weights.
const (
	SchemeNatural item.AptitudeScheme = "natural"
	SchemeCrafted item.AptitudeScheme = "crafted"
)

// affixRounding: anchor-percentage affix values round half up (DEC-2026-078);
// the affix table has no rounding field.
const affixRounding = num.HalfUp

var axisOfUnit = map[string]item.AnchorAxis{"ANCHOR_ATTACK_BPS": item.AxisAttack, "ANCHOR_HP_BPS": item.AxisHP, "ANCHOR_DEFENSE_BPS": item.AxisDefense}

// sameID compares two configuration IDs across the hyphen-to-underscore
// rename of DEC-2026-081.
func sameID(a, b string) bool { return configKey(a) == configKey(b) }

func configKey(id string) string { return strings.ReplaceAll(id, "-", "_") }

func bindItem(c *bctx) (item.Params, error) {
	res := Resolver{Src: c.src}
	sl := "param:" + itemSlotsSet + "/"
	p := item.Params{FormulaVersion: tableVersion(c.src, "item/equipment_templates"), AffixRounding: affixRounding}
	var err error
	if p.Anchors, err = nodeAnchors(c.src); err != nil {
		return p, err
	}
	r := rowReader{res: res, row: map[string]any{}}
	p.LevelsPerNode = int(r.intRef(sl + "levels_per_node"))
	p.NaturalTotal = r.intRef(sl + "natural_total_epu")
	p.AxisShare = item.AxisValuesBPS{Attack: num.BPS(r.intRef(sl + "axis_share.attack")), HP: num.BPS(r.intRef(sl + "axis_share.hp")),
		Defense: num.BPS(r.intRef(sl + "axis_share.defense"))}
	mode, _ := r.value(sl + "base_rounding").(string)
	if p.BaseRounding, err = num.ParseRounding(lowerRounding(mode)); err != nil {
		return p, fmt.Errorf("%sbase_rounding: %w", sl, err)
	}
	if r.err != nil {
		return p, r.err
	}
	for _, s := range c.src.ActiveRows("item/slots") {
		e := asMap(s["base_epu"])
		p.Slots = append(p.Slots, item.SlotRow{Slot: build.SlotID(asString(s["id"])), Weight: num.BPS(intOf(s, "weight_bps")),
			ClassWeapon: s["class_restriction"] == "CLASS_WEAPON",
			BaseEPU:     item.AxisValues{Attack: intOf(e, "attack_epu") / epuScale, HP: intOf(e, "hp_epu") / epuScale, Defense: intOf(e, "defense_epu") / epuScale}})
	}
	for _, q := range rowsByInt(c.src, "item/qualities", "order") {
		p.Qualities = append(p.Qualities, item.QualityRow{Grade: build.Grade(asString(q["id"])), Order: int(intOf(q, "order")),
			Multiplier: num.RatioFP(intOf(q, "base_multiplier_fp"))})
	}
	if err := bindTemplates(c.src, &p); err != nil {
		return p, err
	}
	if err := bindAffixes(c, &p); err != nil {
		return p, err
	}
	if err := bindAptitude(c.src, &p); err != nil {
		return p, err
	}
	return p, bindSets(c, &p)
}

// nodeAnchors reads realm_nodes as node anchors, in node order.
func nodeAnchors(src Source) ([]attr.NodeAnchors, error) {
	var out []attr.NodeAnchors
	for _, n := range rowsByInt(src, "realm/realm_nodes", "node_id") {
		out = append(out, attr.NodeAnchors{Node: build.Node(intOf(n, "node_id")), Realm: build.RealmID(asString(n["realm_id"])),
			Attack: intOf(n, "base_attack"), HP: intOf(n, "base_hp"), Defense: intOf(n, "base_defense"), K: intOf(n, "K")})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("realm/realm_nodes: no rows")
	}
	return out, nil
}

// bindTemplates reads equipment_templates: one template row per template and
// one base-stat row per (node, slot); class weapons share the weapon row.
func bindTemplates(src Source, p *item.Params) error {
	nodesOf := map[string][]int64{}
	for _, a := range p.Anchors {
		nodesOf[string(a.Realm)] = append(nodesOf[string(a.Realm)], int64(a.Node))
	}
	seen := map[string]bool{}
	for _, tp := range src.ActiveRows("item/equipment_templates") {
		row := item.TemplateRow{Template: build.TemplateID(asString(tp["id"])), Slot: build.SlotID(asString(tp["slot_id"])), Realm: build.RealmID(asString(tp["realm_band"]))}
		for _, cl := range asList(tp["allowed_classes"]) {
			row.Classes = append(row.Classes, build.ClassID(asString(cl)))
		}
		p.Templates = append(p.Templates, row)
		realmNodes := nodesOf[string(row.Realm)]
		axes := asList(tp["base_axis"])
		vals := asList(tp["base_value"])
		if len(vals) != len(realmNodes) {
			return fmt.Errorf("item/equipment_templates %s: %d base values for %d nodes", row.Template, len(vals), len(realmNodes))
		}
		for i, v := range vals {
			key := fmt.Sprintf("%d/%s", realmNodes[i], row.Slot)
			if seen[key] {
				continue
			}
			seen[key] = true
			var av item.AxisValues
			for j, a := range axes {
				x, _ := asList(v)[j].(int64)
				switch asString(a) {
				case "ATTACK":
					av.Attack = x
				case "HP":
					av.HP = x
				case "DEFENSE":
					av.Defense = x
				}
			}
			p.BaseStats = append(p.BaseStats, item.BaseStatRow{Node: build.Node(realmNodes[i]), Slot: row.Slot, Stats: av})
		}
	}
	sort.Slice(p.BaseStats, func(i, j int) bool {
		if p.BaseStats[i].Node != p.BaseStats[j].Node {
			return p.BaseStats[i].Node < p.BaseStats[j].Node
		}
		return p.BaseStats[i].Slot < p.BaseStats[j].Slot
	})
	return nil
}

// baseAxisStats are the stats of the base percentage affixes, priced by the
// actual stat amount rather than a cost coefficient (affixes.yaml note).
var baseAxisStats = map[attr.StatID]bool{attr.StatAtkAverage: true, attr.StatHPMax: true, attr.StatDef: true}

func bindAffixes(c *bctx, p *item.Params) error {
	budget, err := oneRow(c.src, "affix/budgets")
	if err != nil {
		return err
	}
	for _, v := range asList(budget["tier_cost_epu"]) {
		n, _ := v.(int64)
		p.TierCost = append(p.TierCost, n/epuScale)
	}
	p.Shares = map[item.EquipType]item.ShareRange{}
	for _, raw := range asList(budget["share_by_type"]) {
		s := asMap(raw)
		p.Shares[item.EquipType(asString(s["equipment_type"]))] = item.ShareRange{BaseMin: num.BPS(intOf(s, "base_share_min_bps")),
			BaseMax: num.BPS(intOf(s, "base_share_max_bps")), ReserveMin: num.BPS(intOf(s, "reserve_min_bps")), ReserveMax: num.BPS(intOf(s, "reserve_max_bps"))}
	}
	p.Roll.Pools = map[build.SlotID][]build.AffixID{}
	for _, a := range c.src.ActiveRows("affix/affixes") {
		row, err := affixRow(a, p.TierCost)
		if err != nil {
			return err
		}
		for _, s := range row.Slots {
			p.Roll.Pools[s] = append(p.Roll.Pools[s], row.Affix)
		}
		p.Affixes = append(p.Affixes, row)
	}
	c.gap("affix/affixes 没有成本系数与场景条件字段（ISS-103）：成本系数由五档 budget_epu ÷ 标称档位成本反推，基础百分比词条按 1.0；场景条件按无条件绑定")
	roll, err := oneRow(c.src, "affix/affix_roll_tables")
	if err != nil {
		return err
	}
	p.Roll.Version = asString(roll["rule_version"])
	p.Roll.Count, p.Roll.Tier = map[build.Grade][]uint64{}, map[build.Grade][]uint64{}
	for _, raw := range asList(roll["affix_count_table"]) {
		r := asMap(raw)
		p.Roll.Count[build.Grade(asString(r["quality_id"]))] = uints(r["count_weights"])
	}
	for _, raw := range asList(roll["affix_tier_table"]) {
		r := asMap(raw)
		p.Roll.Tier[build.Grade(asString(r["quality_id"]))] = uints(r["tier_weights"])
	}
	for _, e := range c.src.ActiveRows("affix/exclusions") {
		row := item.ExclusionRow{Group: asString(e["id"]), Max: int(intOf(e, "max_per_item_count")), ConflictGroups: stringsOf(e["conflict_cooldown_groups"])}
		for _, m := range asList(e["member_affix_ids"]) {
			row.Members = append(row.Members, build.AffixID(asString(m)))
		}
		for _, s := range asList(e["coexist_only_slot_ids"]) {
			row.CoexistOnly = append(row.CoexistOnly, build.SlotID(asString(s)))
		}
		p.Exclusions = append(p.Exclusions, row)
	}
	return nil
}

func affixRow(a map[string]any, tierCost []int64) (item.AffixRow, error) {
	id := build.AffixID(asString(a["id"]))
	row := item.AffixRow{Affix: id, Stat: attr.StatID(asString(a["stat_id"])), Axis: axisOfUnit[asString(a["unit"])]}
	for _, v := range asList(a["tier_values"]) {
		n, _ := v.(int64)
		row.Tiers = append(row.Tiers, n)
	}
	for _, s := range asList(a["eligible_slots"]) {
		row.Slots = append(row.Slots, build.SlotID(asString(s)))
	}
	if baseAxisStats[row.Stat] {
		row.CostCoef = num.RatioOne
		return row, nil
	}
	budgets := asList(a["budget_epu"])
	last := len(tierCost) - 1
	if len(budgets) != len(tierCost) || last < 0 || tierCost[last] <= 0 {
		return row, fmt.Errorf("affix/affixes %s: %d budgets for %d tiers", id, len(budgets), len(tierCost))
	}
	top, _ := budgets[last].(int64)
	coef, err := num.MulDiv(top, num.RatioScale, tierCost[last]*epuScale, num.HalfUp)
	if err != nil {
		return row, fmt.Errorf("affix/affixes %s: cost coefficient: %w", id, err)
	}
	row.CostCoef = num.RatioFP(coef)
	return row, nil
}

func bindAptitude(src Source, p *item.Params) error {
	bands := append([]map[string]any(nil), src.ActiveRows("affix/aptitude_bands")...)
	sort.Slice(bands, func(i, j int) bool { return intOf(bands[i], "min_bps") < intOf(bands[j], "min_bps") })
	crafted, err := Resolver{Src: src}.Value("param:" + craftSet + "/aptitude_weights")
	if err != nil {
		return err
	}
	cw := asMap(crafted)
	var natural, craftedW []uint64
	for _, b := range bands {
		id := asString(b["id"])
		p.AptitudeBands = append(p.AptitudeBands, item.AptitudeBand{Band: id, Min: num.BPS(intOf(b, "min_bps")), Max: num.BPS(intOf(b, "max_bps"))})
		natural = append(natural, uint64(intOf(b, "weight")))
		var w int64
		found := false
		for k, v := range cw {
			if sameID(k, id) {
				w, found = v.(int64)
			}
		}
		if !found {
			return fmt.Errorf("param:%s/aptitude_weights: no weight for band %s", craftSet, id)
		}
		craftedW = append(craftedW, uint64(w))
	}
	p.AptitudeSchemes = map[item.AptitudeScheme][]uint64{SchemeNatural: natural, SchemeCrafted: craftedW}
	return nil
}

func bindSets(c *bctx, p *item.Params) error {
	se := "param:" + setEffectsSet + "/"
	r := rowReader{res: Resolver{Src: c.src}, row: map[string]any{}}
	grade, _ := r.value(se + "pricing_quality").(string)
	p.Pricing = item.PricingParams{FunctionalEPU: item.NewEPU(r.intRef(se+"functional_epu"), epuScale),
		CDShieldHPRatio: num.BPS(r.intRef(se + "cd_shield_hp_ratio_bps")), LuckEPUPerRating: item.NewEPU(r.intRef(se+"luck_epu_per_rating"), epuScale),
		Grade: build.Grade(grade), Aptitude: num.BPS(r.intRef(se + "pricing_aptitude_bps"))}
	effects := effectsByID(c.src)
	for _, e := range c.src.ActiveRows("set/effects") {
		row := item.EffectRow{Effect: asString(e["id"]), Pricing: item.PricingRule(asString(e["pricing_rule"])), CooldownGroup: asString(e["cooldown_group"])}
		if icd := intOf(e, "icd_ms"); icd > 0 {
			row.Trigger = &item.TriggerSpec{ICD: num.Millis(icd), PVPSelfScale: asString(e["pvp_self_effect_scale_ref"]) != ""}
		}
		for _, id := range stringsOf(e["apply_effect_ids"]) {
			if st, ok := permanentStat(effects[id]); ok {
				row.Stats = append(row.Stats, st)
			}
		}
		p.Effects = append(p.Effects, row)
	}
	c.gap("set/effects 没有定价分量与属性字段（ISS-083、ISS-103）：效果按无分量绑定，CFG-CHK-003 的效果定价在分量录入前不判出越线")
	for _, s := range c.src.ActiveRows("set/sets") {
		row := item.SetRow{Set: build.SetID(asString(s["id"])), PieceCount: int(intOf(s, "piece_count")),
			Reserve: num.BPS(intOf(s, "reserved_budget")), MinGrade: build.Grade(asString(s["min_quality_id"])),
			TopRealm: build.RealmID(asString(s["top_threshold_realm_id"])), Class: build.ClassID(asString(s["class_id"]))}
		for _, sl := range asList(s["member_slot_ids"]) {
			row.Slots = append(row.Slots, build.SlotID(asString(sl)))
		}
		for _, raw := range asList(s["thresholds"]) {
			th := asMap(raw)
			row.Thresholds = append(row.Thresholds, item.SetThreshold{Pieces: int(intOf(th, "piece_count")), Effect: asString(th["effect_id"])})
		}
		p.Sets = append(p.Sets, row)
	}
	for _, u := range c.src.ActiveRows("set/unique_items") {
		p.Uniques = append(p.Uniques, item.UniqueRow{Unique: build.UniqueID(asString(u["id"])), Slot: build.SlotID(asString(u["slot_id"])),
			Reserve: num.BPS(intOf(u, "reserved_budget")), Effect: asString(u["effect_id"]), MinGrade: build.Grade(asString(u["min_quality_id"])),
			Class: build.ClassID(asString(u["class_id"]))})
	}
	return r.err
}

func uints(v any) []uint64 {
	var out []uint64
	for _, e := range asList(v) {
		n, _ := e.(int64)
		out = append(out, uint64(n))
	}
	return out
}

func stringsOf(v any) []string {
	var out []string
	for _, e := range asList(v) {
		out = append(out, asString(e))
	}
	return out
}
