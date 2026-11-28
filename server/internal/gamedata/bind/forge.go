package bind

import (
	"fmt"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/forge"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Parameter sets of the production binding.
const (
	enhanceSet = "PROD-ENHANCE-LEVELS-V1"
	inheritSet = "PROD-INHERIT-RULES-V1"
	reforgeSet = "PROD-REFORGE-RULES-V1"
	salvageSet = "PROD-SALVAGE-RULES-V1"
	refineSet  = "PROD-REFINE-MATERIAL-V1"
)

func bindForge(c *bctx) (forge.Params, error) {
	p := forge.Params{FormulaVersion: tableVersion(c.src, "prod/enhance_levels")}
	for _, n := range rowsByInt(c.src, "realm/realm_nodes", "node_id") {
		p.Nodes = append(p.Nodes, forge.NodeRow{Node: build.Node(intOf(n, "node_id")), Realm: build.RealmID(asString(n["realm_id"])), Attack: intOf(n, "base_attack")})
	}
	r := rowReader{res: Resolver{Src: c.src}, row: map[string]any{}}
	mats := map[string]map[string]any{}
	for _, m := range c.src.ActiveRows("prod/refine_material") {
		mats[asString(m["realm"])] = m
	}
	eq := asMap(r.value("param:" + refineSet + "/equivalent"))
	for _, row := range rowsByInt(c.src, "realm/realms", "realm_order") {
		rad, err := radicandOf(intOf(row, "r_ratio_fp"))
		if err != nil {
			return p, err
		}
		id := asString(row["realm_id"])
		m := mats[id]
		if m == nil {
			return p, fmt.Errorf("prod/refine_material: no material for realm %s", id)
		}
		mid := asString(m["id"])
		equiv, _ := eq[mid].(int64)
		p.Realms = append(p.Realms, forge.RealmRow{Realm: build.RealmID(id), Order: int(intOf(row, "realm_order")), Radicand: rad,
			Material: build.MaterialID(mid), Equivalent: equiv})
	}
	for _, s := range c.src.ActiveRows("item/slots") {
		p.Slots = append(p.Slots, forge.SlotWeight{Slot: build.SlotID(asString(s["id"])), Weight: num.BPS(intOf(s, "weight_bps"))})
	}
	bonus := asMap(r.value("param:" + enhanceSet + "/bonus_bps"))
	for _, l := range rowsByInt(c.src, "prod/enhance_levels", "level") {
		lv := intOf(l, "level")
		b, _ := bonus[strconv.FormatInt(lv, 10)].(int64)
		p.Levels = append(p.Levels, forge.LevelRow{Level: int(lv), Bonus: num.BPS(b), SetBaseCost: intOf(l, "base_cost")})
		p.GoldPerMaterial = intOf(l, "gold_per_material")
	}
	en, ih := "param:"+enhanceSet+"/", "param:"+inheritSet+"/"
	p.NodeRefAttack = r.intRef(en + "node_ref_attack")
	p.MinMaterialPerLevel = r.intRef(en + "min_material")
	for _, row := range rowsByInt(c.src, "prod/inherit_rules", "realm_gap") {
		p.Inherit.Retention = append(p.Inherit.Retention, num.BPS(intOf(row, "retention")))
	}
	p.Inherit.OpBase, p.Inherit.OpRefAttack = r.intRef(ih+"op_base"), r.intRef(ih+"op_ref_attack")
	p.Inherit.OpGold, p.Inherit.OpMin = r.intRef(ih+"op_gold"), r.intRef(ih+"op_min")
	craft, err := bindCraft(c.src, &r)
	if err != nil {
		return p, err
	}
	p.Craft = craft
	return p, r.err
}

func bindCraft(src Source, r *rowReader) (forge.CraftParams, error) {
	cr := "param:" + craftSet + "/"
	cp := forge.CraftParams{
		AptitudeScheme: SchemeCrafted,
		QRefAttack:     r.intRef(cr + "q_ref_attack"), CraftBase: r.intRef(cr + "craft_base"), CraftGold: r.intRef(cr + "craft_gold"),
		MinMaterial: r.intRef(cr + "min_material"),
		ReforgeBase: r.intRef("param:" + reforgeSet + "/reforge_base"), ReforgeGold: r.intRef("param:" + reforgeSet + "/reforge_gold"),
		SalvageBase:   r.intRef("param:" + salvageSet + "/salvage_base"),
		UpgradeInputs: r.intRef("param:" + refineSet + "/upgrade_inputs"), UpgradeGold: r.intRef("param:" + refineSet + "/upgrade_gold"),
	}
	reforge := src.ActiveRows("prod/reforge_rules")
	if len(reforge) == 0 {
		return cp, fmt.Errorf("prod/reforge_rules: no rows")
	}
	cp.ReforgeMax = int(intOf(reforge[0], "attempt_limit"))
	for _, q := range rowsByInt(src, "item/qualities", "order") {
		cp.Grades = append(cp.Grades, forge.GradeRow{Grade: build.Grade(asString(q["id"])), Order: int(intOf(q, "order")), Q: num.RatioFP(intOf(q, "base_multiplier_fp"))})
	}
	recipes, rollID, err := craftRecipes(src)
	if err != nil {
		return cp, err
	}
	cp.Recipes = recipes
	roll, err := rowWhere(src, "loot/item_level_rolls", "id", rollID)
	if err != nil {
		return cp, err
	}
	cp.LevelWeights = uints(roll["level_weight"])
	return cp, nil
}

// craftRecipes folds craft_recipes (one row per realm, slot and input grade)
// into one recipe per input grade; every realm and slot must agree, since
// forge.Recipe carries no realm or slot.
func craftRecipes(src Source) ([]forge.Recipe, string, error) {
	byGrade := map[string]forge.Recipe{}
	var order []string
	rollID := ""
	for _, row := range src.ActiveRows("prod/craft_recipes") {
		g := asString(row["input_grade"])
		rc := forge.Recipe{Input: build.Grade(g), Count: int(intOf(row, "count"))}
		ow := asMap(row["output_weights"])
		for _, q := range rowsByInt(src, "item/qualities", "order") {
			if w, ok := ow[asString(q["id"])].(int64); ok {
				rc.Output = append(rc.Output, forge.GradeWeight{Grade: build.Grade(asString(q["id"])), Weight: uint64(w)})
			}
		}
		if prev, ok := byGrade[g]; ok {
			if fmt.Sprint(prev) != fmt.Sprint(rc) {
				return nil, "", fmt.Errorf("prod/craft_recipes %s: recipe for %s differs from other realms or slots", asString(row["id"]), g)
			}
		} else {
			byGrade[g] = rc
			order = append(order, g)
		}
		id := asString(row["item_level_roll_id"])
		if rollID != "" && id != rollID {
			return nil, "", fmt.Errorf("prod/craft_recipes: more than one item level roll (%s, %s)", rollID, id)
		}
		rollID = id
	}
	var out []forge.Recipe
	for _, q := range rowsByInt(src, "item/qualities", "order") {
		if rc, ok := byGrade[asString(q["id"])]; ok {
			out = append(out, rc)
		}
	}
	if len(out) != len(order) {
		return nil, "", fmt.Errorf("prod/craft_recipes: input grade outside item/qualities")
	}
	return out, rollID, nil
}
