package bind

import (
	"fmt"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/loot"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Parameter sets of the loot binding: profile parameters without a field
// (ISS-108) and the equipment luck rule of 02_requirements/07 §10.1.
const (
	lootSet = "LOOT-LOOT-PROFILES-V1"
	luckSet = "LUCK-EQUIP-V1"
)

// sourceTypes of loot/quality_pools mapped to the pool selection rule.
var (
	poolCaveTier = map[string]string{"CAVE_HUANG": "HUANG", "CAVE_XUAN": "XUAN", "CAVE_DI": "DI", "CAVE_TIAN": "TIAN"}
	poolTier     = map[string]loot.Tier{"FIELD_ELITE": "ELITE", "REGION_BOSS": "REGION_BOSS", "TEAM_BOSS_INSTANCE": "RAID_BOSS"}
	soulCaveTier = map[string]string{"CAVE_HUANG": "HUANG", "CAVE_XUAN": "XUAN", "CAVE_DI": "DI", "CAVE_TIAN": "TIAN"}
)

const (
	poolDefaultSource = "NORMAL_FIELD"
	soulDefaultScene  = "FIELD"
	dropOnly          = "DROP_ONLY"
)

// tierOf names the loot tier of a loot profile ID: cave-boss → CAVE_BOSS.
func tierOf(profile string) loot.Tier {
	return loot.Tier(strings.ToUpper(configKey(profile)))
}

// rowSource is satisfied by sources that also expose draft rows.
type rowSource interface {
	Rows(table string) []map[string]any
}

func bindLoot(c *bctx) (loot.Params, error) {
	p := loot.Params{FormulaVersion: tableVersion(c.src, "loot/loot_profiles")}
	opt := optParams{res: Resolver{Src: c.src}, set: lootSet, c: c}
	p.StoneBaseMin = opt.int("stone_base_min", "11§4 普通怪灵石基数下限")
	p.StoneBaseMax = opt.int("stone_base_max", "11§4 普通怪灵石基数上限")
	p.StoneMin = opt.int("stone_min", "11§4 灵石保底")
	if err := bindLootTiers(c, &p, opt); err != nil {
		return p, err
	}
	if err := bindLootRealms(c, &p); err != nil {
		return p, err
	}
	if err := bindLootPools(c, &p, opt); err != nil {
		return p, err
	}
	bindLootItems(c, &p)
	bindLootSouls(c, &p, opt)
	missing := bindLuck(c, &p)
	return p, missing
}

func bindLootTiers(c *bctx, p *loot.Params, opt optParams) error {
	r := rowReader{res: Resolver{Src: c.src}, row: map[string]any{}}
	ref := "param:" + lootSet + "/"
	for _, row := range c.src.ActiveRows("loot/loot_profiles") {
		if asString(row["id"]) == gamedata.EmptyLootProfileID {
			continue // drops nothing until P2 (DEC-2026-135②): not a loot tier
		}
		id := configKey(asString(row["id"]))
		rolls := int(intOf(row, "death_roll_count"))
		t := loot.TierProfile{
			Tier: tierOf(id), EquipRolls: rolls, SoulRolls: 1, MaterialRolls: 1,
			EquipChance: num.BPS(r.intRef(ref + id + ".equip_bps")), SoulChance: num.BPS(r.intRef(ref + id + ".soul_bps")),
			MaterialChance: num.BPS(r.intRef(ref + id + ".material_bps")), MaterialQty: r.intRef(ref + id + ".material_qty"),
			Multiplier: r.intRef(ref + id + ".reward_multiplier"), SharedPool: asString(row["shared_pool"]) != "NONE",
			EssenceChance: num.BPS(opt.int(id+".essence_bps", "洞天精华掉率")), EssenceQty: opt.int(id+".essence_qty", "洞天精华数量"),
			VendorDiscount: opt.int(id+".vendor_discount", "11§4 出装备时的灵石基数扣减"),
		}
		p.Tiers = append(p.Tiers, t)
	}
	return r.err
}

func bindLootRealms(c *bctx, p *loot.Params) error {
	mats := map[string]string{}
	for _, m := range c.src.ActiveRows("prod/refine_material") {
		mats[asString(m["realm"])] = asString(m["id"])
	}
	nodes := map[string][2]build.Node{}
	for _, n := range rowsByInt(c.src, "realm/realm_nodes", "node_id") {
		id, node := asString(n["realm_id"]), build.Node(intOf(n, "node_id"))
		rng, ok := nodes[id]
		if !ok {
			rng[0] = node
		}
		rng[1] = node
		nodes[id] = rng
	}
	for _, row := range rowsByInt(c.src, "realm/realms", "realm_order") {
		rad, err := radicandOf(intOf(row, "r_ratio_fp"))
		if err != nil {
			return err
		}
		id := asString(row["realm_id"])
		p.Realms = append(p.Realms, loot.RealmProfile{Realm: build.RealmID(id), NodeMin: nodes[id][0], NodeMax: nodes[id][1], Radicand: rad,
			NormalCultivation: intOf(row, "normal_kill_cultivation"), Material: build.MaterialID(mats[id])})
	}
	return nil
}

func bindLootPools(c *bctx, p *loot.Params, opt optParams) error {
	for _, q := range rowsByInt(c.src, "item/qualities", "order") {
		g := build.Grade(asString(q["id"]))
		p.Grades = append(p.Grades, g)
		if asString(q["natural_source_rule"]) == dropOnly {
			p.TopGrades = append(p.TopGrades, g)
		}
	}
	var def *loot.PoolRule
	for _, q := range c.src.ActiveRows("loot/quality_pools") {
		pool := loot.QualityPool{ID: asString(q["id"]), Weights: gradeWeights(q["quality_weights"], p.Grades)}
		p.QualityPools = append(p.QualityPools, pool)
		if p.PoolTotal == 0 {
			p.PoolTotal = sumWeights(pool.Weights)
		}
		st := asString(field(q, "pool_source", "source_type"))
		switch {
		case poolCaveTier[st] != "":
			p.PoolSelect = append(p.PoolSelect, loot.PoolRule{CaveTier: poolCaveTier[st], Pool: pool.ID})
		case poolTier[st] != "":
			p.PoolSelect = append(p.PoolSelect, loot.PoolRule{Tier: poolTier[st], Pool: pool.ID})
		case st == poolDefaultSource:
			def = &loot.PoolRule{Pool: pool.ID}
		}
	}
	if def == nil {
		return fmt.Errorf("loot/quality_pools: no %s row", poolDefaultSource)
	}
	p.PoolSelect = append(p.PoolSelect, *def)
	for _, t := range opt.strings("top_grade_tiers", "07§10 只有手动击杀的这些层级能出仙品、神品") {
		p.TopGradeTiers = append(p.TopGradeTiers, loot.Tier(t))
	}
	return nil
}

func gradeWeights(v any, grades []build.Grade) []uint64 {
	m := asMap(v)
	out := make([]uint64, len(grades))
	for i, g := range grades {
		w, _ := m[string(g)].(int64)
		out[i] = uint64(w)
	}
	return out
}

func sumWeights(w []uint64) uint64 {
	var s uint64
	for _, x := range w {
		s += x
	}
	return s
}

func bindLootItems(c *bctx, p *loot.Params) {
	p.LevelsPerNode = int(intOf(firstRow(c.src, "loot/item_level_rolls"), "levels_per_node"))
	p.LevelWeights = uints(firstRow(c.src, "loot/item_level_rolls")["level_weight"])
	if p.LevelsPerNode == 0 {
		p.LevelsPerNode = len(p.LevelWeights)
	}
	for _, s := range c.src.ActiveRows("item/slots") {
		// Every slot is equally likely to drop (02_requirements/10 §10.1);
		// weight_bps is the budget weight, not a drop weight.
		p.Slots = append(p.Slots, loot.SlotWeight{Slot: build.SlotID(asString(s["id"])), Weight: 1})
		if s["class_restriction"] == "CLASS_WEAPON" {
			p.WeaponSlot = build.SlotID(asString(s["id"]))
		}
	}
	for _, cl := range c.src.ActiveRows("class/classes") {
		p.Classes = append(p.Classes, build.ClassID(asString(cl["id"])))
	}
	for _, tp := range c.src.ActiveRows("item/equipment_templates") {
		d := loot.TemplateDef{ID: build.TemplateID(asString(tp["id"])), Realm: build.RealmID(asString(tp["realm_band"])), Slot: build.SlotID(asString(tp["slot_id"]))}
		if cls := stringsOf(tp["allowed_classes"]); len(cls) == 1 && d.Slot == p.WeaponSlot {
			d.Class = build.ClassID(cls[0])
		}
		p.Templates = append(p.Templates, d)
	}
	bindLootReplace(c, p)
}

func firstRow(src Source, table string) map[string]any {
	rows := src.ActiveRows(table)
	if len(rows) == 0 {
		return map[string]any{}
	}
	return rows[0]
}

func bindLootReplace(c *bctx, p *loot.Params) {
	for _, s := range c.src.ActiveRows("set/sets") {
		d := loot.SetDef{ID: build.SetID(asString(s["id"])), Class: build.ClassID(asString(s["class_id"]))}
		for _, sl := range asList(s["member_slot_ids"]) {
			d.Slots = append(d.Slots, build.SlotID(asString(sl)))
		}
		p.Sets = append(p.Sets, d)
	}
	for _, u := range c.src.ActiveRows("set/unique_items") {
		p.Uniques = append(p.Uniques, loot.UniqueDef{ID: build.UniqueID(asString(u["id"])), Slot: build.SlotID(asString(u["slot_id"])), Class: build.ClassID(asString(u["class_id"]))})
	}
	r := rowReader{res: Resolver{Src: c.src}, row: map[string]any{}}
	minGrade := ""
	for _, src := range c.src.ActiveRows("set/sources") {
		sr := rowReader{res: r.res, row: src}
		if p.Replace.SetChance == 0 {
			setRef := sr.refStr("set_replace_rate_bps_ref")
			p.Replace.SetChance = num.BPS(sr.intRef(setRef))
			p.Replace.UniqueChance = num.BPS(sr.ref("unique_replace_rate_bps_ref"))
			p.Replace.SetLevelMin = int(sr.intRef(sr.sibling(setRef, "set_level_min")))
			p.Replace.UniqueLevelMin = int(sr.intRef(sr.sibling(setRef, "unique_level_min")))
			minGrade = asString(asMap(src["eligibility"])["min_quality_id"])
		}
		variant := loot.Variant(asString(src["variant"]))
		for _, m := range asList(src["monster_ids"]) {
			if sets := stringsOf(src["set_ids"]); len(sets) > 0 {
				ss := loot.SetSource{Source: asString(m), Variant: variant}
				for _, s := range sets {
					ss.Sets = append(ss.Sets, build.SetID(s))
				}
				p.SetSources = append(p.SetSources, ss)
			}
			if us := stringsOf(src["unique_ids"]); len(us) > 0 {
				uu := loot.UniqueSource{Source: asString(m), Variant: variant}
				for _, u := range us {
					uu.Uniques = append(uu.Uniques, build.UniqueID(u))
				}
				p.UniqueSources = append(p.UniqueSources, uu)
			}
		}
	}
	p.Replace.MinGrade = build.Grade(minGrade)
	// Replacement runs on elite and above (set/sources eligibility.min_rank);
	// a tier that rolls no equipment (the tutorial fox's, ISS-330) has
	// nothing to replace.
	for _, t := range p.Tiers {
		if t.Tier != "NORMAL" && t.Tier != "RARE" && t.EquipRolls > 0 {
			p.Replace.Tiers = append(p.Replace.Tiers, t.Tier)
		}
	}
}

func bindLootSouls(c *bctx, p *loot.Params, opt optParams) {
	for _, q := range c.src.ActiveRows("soul/soul_quality_pools") {
		pool := loot.QualityPool{ID: asString(q["id"]), Weights: gradeWeights(q["quality_weights"], p.Grades)}
		p.SoulQualityPools = append(p.SoulQualityPools, pool)
		if p.SoulPoolTotal == 0 {
			p.SoulPoolTotal = sumWeights(pool.Weights)
		}
		if ct := soulCaveTier[asString(q["pool_scene"])]; ct != "" {
			p.SoulPoolSelect = append(p.SoulPoolSelect, loot.PoolRule{CaveTier: ct, Pool: pool.ID})
		}
	}
	for _, q := range c.src.ActiveRows("soul/soul_quality_pools") {
		if asString(q["pool_scene"]) == soulDefaultScene {
			p.SoulPoolSelect = append(p.SoulPoolSelect, loot.PoolRule{Pool: asString(q["id"])})
		}
	}
	regions := map[string]*loot.RegionSpecies{}
	var order []string
	for _, s := range c.src.ActiveRows("soul/soul_species") {
		for _, raw := range asList(s["regions"]) {
			m := asMap(raw)
			id := asString(m["region_id"])
			if regions[id] == nil {
				regions[id] = &loot.RegionSpecies{Region: id}
				order = append(order, id)
			}
			sp := build.SpeciesID(asString(s["id"]))
			if asString(m["rarity"]) == "RARE" {
				regions[id].Rare = append(regions[id].Rare, sp)
			} else {
				regions[id].Common = append(regions[id].Common, sp)
			}
		}
	}
	for _, id := range order {
		p.Regions = append(p.Regions, *regions[id])
	}
	for _, t := range opt.strings("rare_species_tiers", "10§11 能出稀有物种的层级") {
		p.RareSpeciesTiers = append(p.RareSpeciesTiers, loot.Tier(t))
	}
	for _, t := range opt.strings("instance_no_soul_tiers", "10§10.2 实例版不出天然兽魂的层级") {
		p.InstanceNoSoulTiers = append(p.InstanceNoSoulTiers, loot.Tier(t))
	}
	p.Monsters = lootMonsters(c)
}

// lootMonsters reads monster_templates. Most templates are still drafts
// (behaviour and assets left empty until their phase), so draft rows are
// read beside the active ones for the simulation inputs and reported as a
// gap: activating some templates (P2-D04 m101–m103) must not drop the rest
// from the simulation.
func lootMonsters(c *bctx) []loot.MonsterDef {
	var rows []map[string]any
	for _, r := range c.src.ActiveRows("monster/monster_templates") {
		// Monsters on the empty placeholder drop nothing (DEC-2026-135②): no
		// tier, no source of any item.
		if asString(r["loot_profile_id"]) != gamedata.EmptyLootProfileID {
			rows = append(rows, r)
		}
	}
	if rs, ok := c.src.(rowSource); ok {
		drafts := 0
		for _, r := range rs.Rows("monster/monster_templates") {
			if asString(r["status"]) == "draft" && asString(r["loot_profile_id"]) != gamedata.EmptyLootProfileID {
				rows = append(rows, r)
				drafts++
			}
		}
		if drafts > 0 {
			c.gap("monster/monster_templates 有 %d 个草稿模板：掉落绑定读草稿行作为仿真与来源可达性的输入", drafts)
		}
	}
	var out []loot.MonsterDef
	for _, m := range rows {
		d := loot.MonsterDef{ID: asString(m["id"]), Tier: tierOf(asString(m["loot_profile_id"])),
			NodeMin: build.Node(intField(m, "node_lo", "node_min")), NodeMax: build.Node(intField(m, "node_hi", "node_max"))}
		if regs := stringsOf(m["region_tags"]); len(regs) > 0 {
			d.Region = regs[0]
		}
		for _, raw := range asList(m["soul_species_pool"]) {
			sw := asMap(raw)
			d.Species = append(d.Species, loot.SpeciesWeight{Species: build.SpeciesID(asString(sw["species_id"])), Weight: uint64(intOf(sw, "weight"))})
		}
		out = append(out, d)
	}
	return out
}

// bindLuck reads LUCK-EQUIP-V1. The set is not in the configuration yet;
// without its two grades the loot parameters cannot validate.
func bindLuck(c *bctx, p *loot.Params) error {
	if _, ok := c.src.ParamSet(luckSet); !ok {
		return fmt.Errorf("%w: parameter set %s（07§10.1 幸运规则：每点、上限、最大幸运、被加权品阶与扣减品阶、计入的层级）", ErrMissingParam, luckSet)
	}
	opt := optParams{res: Resolver{Src: c.src}, set: luckSet, c: c}
	p.Luck = loot.LuckRule{PerPoint: num.BPS(opt.int("per_point_bps", "幸运每点")), Cap: num.BPS(opt.int("cap_bps", "幸运上限")),
		MaxLuck: opt.int("max_luck", "最大幸运")}
	if g := opt.strings("boosted_quality", "被加权品阶"); len(g) == 1 {
		p.Luck.Boosted = build.Grade(g[0])
	}
	if g := opt.strings("donor_quality", "扣减品阶"); len(g) == 1 {
		p.Luck.Donor = build.Grade(g[0])
	}
	for _, t := range opt.strings("ordinary_tiers", "计入幸运的层级") {
		p.Luck.Tiers = append(p.Luck.Tiers, loot.Tier(t))
	}
	if opt.err != nil {
		return opt.err
	}
	return nil
}
