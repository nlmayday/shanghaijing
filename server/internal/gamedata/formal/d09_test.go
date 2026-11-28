package formal

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/forge"
	"github.com/nlmayday/shanghaijing/server/internal/rules/forge/forgetest"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item/itemtest"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// P0-D09: equipment templates, qualities and aptitude, affixes, sets and
// uniques, production rules (02_requirements/07, 21, 22; 06_data/04 §6).

const epuScale = 10000 // x-scale of every EPU field

// testClass maps a formal class ID to the B-line test class ID.
func testClass(id string) build.ClassID {
	for k, v := range testClassIDs {
		if v == id {
			return build.ClassID(k)
		}
	}
	return build.ClassID(id)
}

// testEffect maps a set/effects ID to the B-line test effect ID:
// set-qm-2 → qm2, uni-sword-soul → u_sword_soul.
func testEffect(id string) string {
	if rest, ok := strings.CutPrefix(id, "set-"); ok {
		return strings.ReplaceAll(rest, "-", "")
	}
	return "u_" + strings.ReplaceAll(strings.TrimPrefix(id, "uni-"), "-", "_")
}

func underscore(id string) string { return strings.ReplaceAll(id, "-", "_") }

func realmOrder(t *testing.T) []string {
	t.Helper()
	realms := table(t, "realm/realms")
	sort.Slice(realms, func(i, j int) bool { return ival(t, realms[i]["realm_order"]) < ival(t, realms[j]["realm_order"]) })
	var out []string
	for _, r := range realms {
		out = append(out, str(r["id"]))
	}
	return out
}

// itemParams binds item.Params from the formal configuration. The effect
// pricing components and the affix condition tags have no config field yet
// (ISS-083, ISS-103); they stay from the B-line files.
func itemParams(t *testing.T) item.Params {
	t.Helper()
	p := itemtest.Load(t, rulesDir)
	const sl = "param:ITEM-SLOTS-V1/"
	p.Anchors = nil
	nodes := table(t, "realm/realm_nodes")
	sort.Slice(nodes, func(i, j int) bool { return ival(t, nodes[i]["node_id"]) < ival(t, nodes[j]["node_id"]) })
	for _, n := range nodes {
		p.Anchors = append(p.Anchors, attr.NodeAnchors{Node: build.Node(ival(t, n["node_id"])), Realm: build.RealmID(str(n["realm_id"])),
			Attack: ival(t, n["base_attack"]), HP: ival(t, n["base_hp"]), Defense: ival(t, n["base_defense"]), K: ival(t, n["K"])})
	}
	p.LevelsPerNode = int(paramNum(t, sl+"levels_per_node"))
	p.NaturalTotal = paramNum(t, sl+"natural_total_epu")
	p.AxisShare = item.AxisValuesBPS{Attack: num.BPS(paramNum(t, sl+"axis_share.attack")), HP: num.BPS(paramNum(t, sl+"axis_share.hp")),
		Defense: num.BPS(paramNum(t, sl+"axis_share.defense"))}
	p.Slots = nil
	for _, s := range table(t, "item/slots") {
		e := obj(s["base_epu"])
		p.Slots = append(p.Slots, item.SlotRow{Slot: build.SlotID(str(s["id"])), Weight: num.BPS(ival(t, s["weight_bps"])),
			ClassWeapon: s["class_restriction"] == "CLASS_WEAPON",
			BaseEPU:     item.AxisValues{Attack: ival(t, e["attack_epu"]) / epuScale, HP: ival(t, e["hp_epu"]) / epuScale, Defense: ival(t, e["defense_epu"]) / epuScale}})
	}
	p.Qualities = nil
	for _, q := range table(t, "item/qualities") {
		p.Qualities = append(p.Qualities, item.QualityRow{Grade: build.Grade(str(q["id"])), Order: int(ival(t, q["order"])),
			Multiplier: num.RatioFP(ival(t, q["base_multiplier_fp"]))})
	}
	bindTemplates(t, &p)
	bindAffixes(t, &p)
	bindSets(t, &p)
	if err := p.Validate(); err != nil {
		t.Fatalf("item.Params from config: %v", err)
	}
	return p
}

func bindTemplates(t *testing.T, p *item.Params) {
	t.Helper()
	p.Templates, p.BaseStats = nil, nil
	nodesOf := map[string][]int64{}
	for _, n := range table(t, "realm/realm_nodes") {
		nodesOf[str(n["realm_id"])] = append(nodesOf[str(n["realm_id"])], ival(t, n["node_id"]))
	}
	seen := map[string]bool{}
	for _, tp := range table(t, "item/equipment_templates") {
		row := item.TemplateRow{Template: build.TemplateID(str(tp["id"])), Slot: build.SlotID(str(tp["slot_id"])), Realm: build.RealmID(str(tp["realm_band"]))}
		for _, c := range strs(tp["allowed_classes"]) {
			row.Classes = append(row.Classes, testClass(c))
		}
		p.Templates = append(p.Templates, row)
		realmNodes := nodesOf[str(tp["realm_band"])]
		sort.Slice(realmNodes, func(i, j int) bool { return realmNodes[i] < realmNodes[j] })
		axes := strs(tp["base_axis"])
		for i, vals := range list(tp["base_value"]) {
			key := fmt.Sprintf("%d/%s", realmNodes[i], row.Slot)
			var v item.AxisValues
			for j, a := range axes {
				x := ival(t, list(vals)[j])
				switch a {
				case "ATTACK":
					v.Attack = x
				case "HP":
					v.HP = x
				case "DEFENSE":
					v.Defense = x
				}
			}
			if seen[key] {
				continue // four class weapons share the weapon row
			}
			seen[key] = true
			p.BaseStats = append(p.BaseStats, item.BaseStatRow{Node: build.Node(realmNodes[i]), Slot: row.Slot, Stats: v})
		}
	}
	sort.Slice(p.BaseStats, func(i, j int) bool {
		if p.BaseStats[i].Node != p.BaseStats[j].Node {
			return p.BaseStats[i].Node < p.BaseStats[j].Node
		}
		return p.BaseStats[i].Slot < p.BaseStats[j].Slot
	})
}

var axisOfUnit = map[string]item.AnchorAxis{"ANCHOR_ATTACK_BPS": "attack", "ANCHOR_HP_BPS": "hp", "ANCHOR_DEFENSE_BPS": "defense"}

func bindAffixes(t *testing.T, p *item.Params) {
	t.Helper()
	conds := map[build.AffixID]attr.ConditionTag{}
	coefs := map[build.AffixID]num.RatioFP{}
	for _, a := range p.Affixes {
		conds[a.Affix], coefs[a.Affix] = a.Condition, a.CostCoef
	}
	var specials []item.AffixRow
	for _, a := range p.Affixes {
		if a.Special {
			specials = append(specials, a)
		}
	}
	p.Affixes = nil
	p.Roll.Pools = map[build.SlotID][]build.AffixID{}
	for _, a := range table(t, "affix/affixes") {
		id := build.AffixID(str(a["id"]))
		row := item.AffixRow{Affix: id, Stat: attr.StatID(str(a["stat_id"])), Condition: conds[id], Axis: axisOfUnit[str(a["unit"])],
			CostCoef: coefs[id]}
		for _, v := range list(a["tier_values"]) {
			row.Tiers = append(row.Tiers, ival(t, v))
		}
		for _, s := range strs(a["eligible_slots"]) {
			row.Slots = append(row.Slots, build.SlotID(s))
			p.Roll.Pools[build.SlotID(s)] = append(p.Roll.Pools[build.SlotID(s)], id)
		}
		p.Affixes = append(p.Affixes, row)
	}
	p.Affixes = append(p.Affixes, specials...)
	roll := table(t, "affix/affix_roll_tables")[0]
	p.Roll.Version = str(roll["rule_version"])
	p.Roll.Count, p.Roll.Tier = map[build.Grade][]uint64{}, map[build.Grade][]uint64{}
	for _, raw := range list(roll["affix_count_table"]) {
		r := obj(raw)
		p.Roll.Count[build.Grade(str(r["quality_id"]))] = uints(t, r["count_weights"])
	}
	for _, raw := range list(roll["affix_tier_table"]) {
		r := obj(raw)
		p.Roll.Tier[build.Grade(str(r["quality_id"]))] = uints(t, r["tier_weights"])
	}
	budget := table(t, "affix/budgets")[0]
	p.TierCost = nil
	for _, v := range list(budget["tier_cost_epu"]) {
		p.TierCost = append(p.TierCost, ival(t, v)/epuScale)
	}
	p.Shares = map[item.EquipType]item.ShareRange{}
	for _, raw := range list(budget["share_by_type"]) {
		s := obj(raw)
		p.Shares[item.EquipType(str(s["equipment_type"]))] = item.ShareRange{BaseMin: num.BPS(ival(t, s["base_share_min_bps"])),
			BaseMax: num.BPS(ival(t, s["base_share_max_bps"])), ReserveMin: num.BPS(ival(t, s["reserve_min_bps"])), ReserveMax: num.BPS(ival(t, s["reserve_max_bps"]))}
	}
	p.Exclusions = nil
	for _, e := range table(t, "affix/exclusions") {
		row := item.ExclusionRow{Group: underscore(str(e["id"])), Max: int(ival(t, e["max_per_item_count"]))}
		for _, m := range strs(e["member_affix_ids"]) {
			row.Members = append(row.Members, build.AffixID(m))
		}
		for _, s := range strs(e["coexist_only_slot_ids"]) {
			row.CoexistOnly = append(row.CoexistOnly, build.SlotID(s))
		}
		row.ConflictGroups = strs(e["conflict_cooldown_groups"])
		p.Exclusions = append(p.Exclusions, row)
	}
	p.AptitudeBands = nil
	natural := []uint64{}
	bands := table(t, "affix/aptitude_bands")
	sort.Slice(bands, func(i, j int) bool { return ival(t, bands[i]["min_bps"]) < ival(t, bands[j]["min_bps"]) })
	for _, b := range bands {
		p.AptitudeBands = append(p.AptitudeBands, item.AptitudeBand{Band: underscore(str(b["id"])), Min: num.BPS(ival(t, b["min_bps"])), Max: num.BPS(ival(t, b["max_bps"]))})
		natural = append(natural, uint64(ival(t, b["weight"])))
	}
	p.AptitudeSchemes["natural"] = natural
}

func uints(t *testing.T, v any) []uint64 {
	t.Helper()
	var out []uint64
	for _, e := range list(v) {
		out = append(out, uint64(ival(t, e)))
	}
	return out
}

func bindSets(t *testing.T, p *item.Params) {
	t.Helper()
	const se = "param:SET-EFFECTS-V1/"
	p.Pricing = item.PricingParams{FunctionalEPU: item.NewEPU(paramNum(t, se+"functional_epu"), epuScale),
		CDShieldHPRatio: num.BPS(paramNum(t, se+"cd_shield_hp_ratio_bps")), LuckEPUPerRating: item.NewEPU(paramNum(t, se+"luck_epu_per_rating"), epuScale),
		Grade: build.Grade(str(param(t, se+"pricing_quality"))), Aptitude: num.BPS(paramNum(t, se+"pricing_aptitude_bps"))}
	p.Sets = nil
	for _, s := range table(t, "set/sets") {
		row := item.SetRow{Set: build.SetID(underscore(str(s["id"]))), PieceCount: int(ival(t, s["piece_count"])),
			Reserve: num.BPS(ival(t, s["reserved_budget"])), MinGrade: build.Grade(str(s["min_quality_id"])),
			TopRealm: build.RealmID(str(s["top_threshold_realm_id"]))}
		if c := str(s["class_id"]); c != "" {
			row.Class = testClass(c)
		}
		for _, sl := range strs(s["member_slot_ids"]) {
			row.Slots = append(row.Slots, build.SlotID(sl))
		}
		for _, raw := range list(s["thresholds"]) {
			th := obj(raw)
			row.Thresholds = append(row.Thresholds, item.SetThreshold{Pieces: int(ival(t, th["piece_count"])), Effect: testEffect(str(th["effect_id"]))})
		}
		p.Sets = append(p.Sets, row)
	}
	p.Uniques = nil
	for _, u := range table(t, "set/unique_items") {
		row := item.UniqueRow{Unique: build.UniqueID(underscore(str(u["id"]))), Slot: build.SlotID(str(u["slot_id"])),
			Reserve: num.BPS(ival(t, u["reserved_budget"])), Effect: testEffect(str(u["effect_id"])), MinGrade: build.Grade(str(u["min_quality_id"]))}
		if c := str(u["class_id"]); c != "" {
			row.Class = testClass(c)
		}
		p.Uniques = append(p.Uniques, row)
	}
}

// TestD09Counts is the count part of CFG-CHK-003: 8 slots, 55 templates
// (each realm four class weapons and seven generic slots), 7 sets, 8 uniques.
func TestD09Counts(t *testing.T) {
	slots := table(t, "item/slots")
	templates := table(t, "item/equipment_templates")
	if len(slots) != 8 || len(templates) != 55 || len(table(t, "set/sets")) != 7 || len(table(t, "set/unique_items")) != 8 {
		t.Fatalf("slots %d templates %d sets %d uniques %d", len(slots), len(templates), len(table(t, "set/sets")), len(table(t, "set/unique_items")))
	}
	per := map[string]map[string]int{}
	for _, tp := range templates {
		r := str(tp["realm_band"])
		if per[r] == nil {
			per[r] = map[string]int{}
		}
		k := str(tp["slot_id"])
		if k == "weapon" {
			k += "/" + strings.Join(strs(tp["allowed_classes"]), ",")
		}
		per[r][k]++
	}
	for _, r := range realmOrder(t) {
		if len(per[r]) != 11 {
			t.Errorf("realm %s: %d distinct template kinds %v, want 11", r, len(per[r]), per[r])
		}
		for _, c := range []string{"qmj", "zyw", "bcd", "wly"} {
			if per[r]["weapon/"+c] != 1 {
				t.Errorf("realm %s: %d weapons for class %s", r, per[r]["weapon/"+c], c)
			}
		}
	}
}

// TestD09BaseBudgetAndAxes: slot weights and the base EPU table (07 §6), the
// twenty-node base table equals the B-line file and every node's full set
// carries 50% attack, 40% HP and 50% defense of the anchors (21 §9 check 3).
func TestD09BaseBudgetAndAxes(t *testing.T) {
	p := itemParams(t)
	var w int64
	var epu item.AxisValues
	for _, s := range p.Slots {
		w += int64(s.Weight)
		epu.Attack += s.BaseEPU.Attack
		epu.HP += s.BaseEPU.HP
		epu.Defense += s.BaseEPU.Defense
	}
	if w != 10000 || epu != (item.AxisValues{Attack: 1100, HP: 500, Defense: 500}) {
		t.Errorf("slot weights %d, base EPU %+v; want 10000 and 1100/500/500", w, epu)
	}
	want := map[string]item.AxisValues{}
	for _, f := range textRows(t, "item", "base_stats.txt") {
		want[f[0]+"/"+f[1]] = item.AxisValues{Attack: atoi(t, f[2]), HP: atoi(t, f[3]), Defense: atoi(t, f[4])}
	}
	sums := map[build.Node]item.AxisValues{}
	for _, b := range p.BaseStats {
		if got, w := b.Stats, want[fmt.Sprintf("%d/%s", b.Node, b.Slot)]; got != w {
			t.Errorf("node %d %s base %+v, B-line file %+v", b.Node, b.Slot, got, w)
		}
		s := sums[b.Node]
		sums[b.Node] = item.AxisValues{Attack: s.Attack + b.Stats.Attack, HP: s.HP + b.Stats.HP, Defense: s.Defense + b.Stats.Defense}
	}
	if len(p.BaseStats) != 160 {
		t.Fatalf("%d base rows, want 20 nodes × 8 slots", len(p.BaseStats))
	}
	half := func(v int64, bps num.BPS) int64 { return (v*int64(bps) + 5000) / 10000 }
	for _, a := range p.Anchors {
		s := sums[a.Node]
		if s.Attack != half(a.Attack, p.AxisShare.Attack) || s.HP != half(a.HP, p.AxisShare.HP) || s.Defense != half(a.Defense, p.AxisShare.Defense) {
			t.Errorf("node %d full set %+v, anchors %d/%d/%d", a.Node, s, a.Attack, a.HP, a.Defense)
		}
	}
}

// TestD09Affixes: 22 families, each with stat, eligible slots, five tier
// values and the actual EPU per tier (07 §7) matching the B-line file.
func TestD09Affixes(t *testing.T) {
	rows := byKey(t, table(t, "affix/affixes"), "id")
	lines := textRows(t, "item", "affixes.txt")
	if len(rows) != 22 || len(lines) != 22 {
		t.Fatalf("%d affixes, B-line file %d, want 22", len(rows), len(lines))
	}
	tierCost := []int64{5, 8, 12, 18, 25}
	axisEPU := map[string]int64{"attack": 2200, "hp": 1250, "defense": 1000} // EPU per anchor 100% (07 §6)
	for _, f := range lines {
		a := rows[f[0]]
		if a == nil {
			t.Errorf("affix %s missing", f[0])
			continue
		}
		var tiers []string
		for _, v := range list(a["tier_values"]) {
			tiers = append(tiers, fmt.Sprint(ival(t, v)))
		}
		if str(a["stat_id"]) != f[1] || !slices.Equal(tiers, f[4:9]) || strings.Join(strs(a["eligible_slots"]), ",") != f[10] {
			t.Errorf("affix %s: %v %v %v, B-line file %v", f[0], a["stat_id"], tiers, strs(a["eligible_slots"]), f)
		}
		if ax := axisOfUnit[str(a["unit"])]; string(ax) != strings.ReplaceAll(f[3], "-", "") {
			t.Errorf("affix %s unit %v, B-line axis %s", f[0], a["unit"], f[3])
		}
		coef := atoi(t, f[9])
		for i, v := range list(a["budget_epu"]) {
			want := tierCost[i] * coef // EPU × 10000
			if f[3] != "-" {
				want = atoi(t, f[4+i]) * axisEPU[f[3]] * coef / 10000
			}
			if got := ival(t, v); got != want {
				t.Errorf("affix %s T%d budget_epu %d, want %d", f[0], i+1, got, want)
			}
		}
	}
}

// TestD09RollTablesCoverage is CFG-CHK-020 for the item tables: count, tier
// and family tables cover every quality and the eight slots, and match the
// B-line AFFIX-ROLL-V1 file.
func TestD09RollTablesCoverage(t *testing.T) {
	p := itemParams(t)
	ref := itemtest.Load(t, rulesDir)
	for _, g := range []build.Grade{"fan", "ling", "bao", "xian", "shen"} {
		if !slices.Equal(p.Roll.Count[g], ref.Roll.Count[g]) || !slices.Equal(p.Roll.Tier[g], ref.Roll.Tier[g]) {
			t.Errorf("quality %s count %v tier %v, B-line %v %v", g, p.Roll.Count[g], p.Roll.Tier[g], ref.Roll.Count[g], ref.Roll.Tier[g])
		}
	}
	wantN := map[build.SlotID]int{"weapon": 10, "robe": 7, "crown": 7, "bracer": 6, "boots": 5, "necklace": 11, "ring": 8, "pendant": 11}
	for _, s := range p.Slots {
		if len(p.Roll.Pools[s.Slot]) != wantN[s.Slot] {
			t.Errorf("slot %s has %d legal families, want %d (07 §7.3)", s.Slot, len(p.Roll.Pools[s.Slot]), wantN[s.Slot])
		}
	}
	if !slices.Equal(p.AptitudeSchemes["natural"], ref.AptitudeSchemes["natural"]) || !slices.Equal(p.AptitudeBands, ref.AptitudeBands) {
		t.Errorf("aptitude bands %v %v, B-line %v %v", p.AptitudeBands, p.AptitudeSchemes["natural"], ref.AptitudeBands, ref.AptitudeSchemes["natural"])
	}
	if !slices.Equal(p.TierCost, ref.TierCost) {
		t.Errorf("tier cost %v, B-line %v", p.TierCost, ref.TierCost)
	}
	for k, v := range ref.Shares {
		if p.Shares[k] != v {
			t.Errorf("share %s %+v, B-line %+v", k, p.Shares[k], v)
		}
	}
}

// TestD09SetUniquePricing: every set threshold and unique effect passes the
// P0-B06 pricing check, and set/effects.budget_epu is the priced value.
func TestD09SetUniquePricing(t *testing.T) {
	p := itemParams(t)
	viol, err := item.CheckEffectPricing(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range viol {
		t.Errorf("pricing violation: %+v", v)
	}
	effects := table(t, "set/effects")
	if len(effects) != 29 {
		t.Errorf("%d set/effects rows, want 21 thresholds + 8 uniques", len(effects))
	}
	for _, e := range effects {
		price, err := item.PriceEffect(p, testEffect(str(e["id"])))
		if err != nil {
			t.Errorf("%s: %v", e["id"], err)
			continue
		}
		want, err := price.MulInt(epuScale).Round(num.Floor)
		if err != nil {
			t.Fatal(err)
		}
		if got := ival(t, e["budget_epu"]); got != want {
			t.Errorf("%s budget_epu %d, priced %d", e["id"], got, want)
		}
	}
}

// TestD09ProdFormulaOnly: the production tables keep formula versions, base
// sequences, slot weights and rule enums only; the costs they generate match
// 22 §2.1, §4.2, §5 and BG-08 (node 20 full set +0→+12).
func TestD09ProdFormulaOnly(t *testing.T) {
	levels := table(t, "prod/enhance_levels")
	if len(levels) != 12 {
		t.Fatalf("%d enhance levels, want +1..+12", len(levels))
	}
	for _, tb := range []string{"prod/enhance_levels", "prod/craft_recipes", "prod/reforge_rules", "prod/salvage_rules", "prod/inherit_rules"} {
		for _, r := range table(t, tb) {
			for _, k := range []string{"node", "node_id", "slot_cost", "cost_table"} {
				if _, ok := r[k]; ok {
					t.Errorf("%s row %v stores %s", tb, r["id"], k)
				}
			}
		}
	}
	p := forgeParams(t)
	c, err := forge.SetEnhanceCost(p, 20, 0, 12)
	if err != nil {
		t.Fatal(err)
	}
	if c.Materials != 1147 || c.StoneBase != 13764 || c.Stone != 55056 {
		t.Errorf("BG-08 node 20 full set +0→+12 %+v, want 1147 / 13764 / 55056", c)
	}
	for _, f := range textRows(t, "forge", "enhance_expect.txt") {
		if f[0] == "slot20" { // 22 §2.2: node 20 per slot and level
			for lv := 1; lv <= 12; lv++ {
				c, err := forge.EnhanceCost(p, 20, build.SlotID(f[1]), lv)
				if err != nil || c.Materials != atoi(t, f[1+lv]) {
					t.Errorf("node 20 %s +%d materials %d %v, B-line %s", f[1], lv, c.Materials, err, f[1+lv])
				}
			}
			continue
		}
		c, err := forge.SetEnhanceCost(p, build.Node(atoi(t, f[0])), 0, 12)
		if err != nil || c.Materials != atoi(t, f[1]) || c.StoneBase != atoi(t, f[2]) {
			t.Errorf("node %s enhance %+v %v, B-line %s/%s", f[0], c, err, f[1], f[2])
		}
	}
	for _, f := range textRows(t, "forge", "craft_expect.txt") {
		if f[0] == "node20" { // 22 §6: salvage yield per slot and grade at node 20
			for i, g := range []build.Grade{"fan", "ling", "bao", "xian", "shen"} {
				y, err := forge.SalvageYield(p, 20, build.SlotID(f[1]), g)
				if err != nil || y != atoi(t, f[6+i]) {
					t.Errorf("salvage node 20 %s %s = %d %v, B-line %s", f[1], g, y, err, f[6+i])
				}
			}
			continue
		}
		n := build.Node(atoi(t, f[1]))
		var sum forge.LevelCost
		for _, s := range p.Slots {
			var cc forge.LevelCost
			var err error
			if f[0] == "craft" {
				cc, err = forge.CraftCost(p, n, s.Slot)
			} else {
				cc, err = forge.ReforgeCost(p, n, s.Slot)
			}
			if err != nil {
				t.Fatal(err)
			}
			sum.Materials += cc.Materials
			sum.StoneBase += cc.StoneBase
		}
		if sum.Materials != atoi(t, f[2]) || sum.StoneBase != atoi(t, f[3]) {
			t.Errorf("%s node %d %+v, B-line %s/%s", f[0], n, sum, f[2], f[3])
		}
	}
}

// forgeParams binds forge.Params from the formal configuration.
func forgeParams(t *testing.T) forge.Params {
	t.Helper()
	p := forge.Params{FormulaVersion: "formal"}
	for _, n := range table(t, "realm/realm_nodes") {
		p.Nodes = append(p.Nodes, forge.NodeRow{Node: build.Node(ival(t, n["node_id"])), Realm: build.RealmID(str(n["realm_id"])), Attack: ival(t, n["base_attack"])})
	}
	sort.Slice(p.Nodes, func(i, j int) bool { return p.Nodes[i].Node < p.Nodes[j].Node })
	mats := map[string]map[string]any{}
	for _, m := range table(t, "prod/refine_material") {
		mats[str(m["realm"])] = m
	}
	eq := obj(param(t, "param:PROD-REFINE-MATERIAL-V1/equivalent"))
	rp := realmParams(t)
	for _, r := range rp.Realms {
		m := mats[string(r.Realm)]
		p.Realms = append(p.Realms, forge.RealmRow{Realm: r.Realm, Order: r.Order, Radicand: r.Radicand,
			Material: build.MaterialID(str(m["id"])), Equivalent: ival(t, eq[str(m["id"])])})
	}
	for _, s := range table(t, "item/slots") {
		p.Slots = append(p.Slots, forge.SlotWeight{Slot: build.SlotID(str(s["id"])), Weight: num.BPS(ival(t, s["weight_bps"]))})
	}
	levels := table(t, "prod/enhance_levels")
	sort.Slice(levels, func(i, j int) bool { return ival(t, levels[i]["level"]) < ival(t, levels[j]["level"]) })
	bonus := obj(param(t, "param:PROD-ENHANCE-LEVELS-V1/bonus_bps"))
	for _, l := range levels {
		p.Levels = append(p.Levels, forge.LevelRow{Level: int(ival(t, l["level"])), Bonus: num.BPS(ival(t, bonus[fmt.Sprint(ival(t, l["level"]))])),
			SetBaseCost: ival(t, l["base_cost"])})
		p.GoldPerMaterial = ival(t, l["gold_per_material"])
	}
	const en, ih, cr = "param:PROD-ENHANCE-LEVELS-V1/", "param:PROD-INHERIT-RULES-V1/", "param:PROD-CRAFT-RECIPES-V1/"
	p.NodeRefAttack = paramNum(t, en+"node_ref_attack")
	p.MinMaterialPerLevel = paramNum(t, en+"min_material")
	inherit := table(t, "prod/inherit_rules")
	sort.Slice(inherit, func(i, j int) bool { return ival(t, inherit[i]["realm_gap"]) < ival(t, inherit[j]["realm_gap"]) })
	for _, r := range inherit {
		p.Inherit.Retention = append(p.Inherit.Retention, num.BPS(ival(t, r["retention"])))
	}
	p.Inherit.OpBase, p.Inherit.OpRefAttack = paramNum(t, ih+"op_base"), paramNum(t, ih+"op_ref_attack")
	p.Inherit.OpGold, p.Inherit.OpMin = paramNum(t, ih+"op_gold"), paramNum(t, ih+"op_min")
	ref := forgetest.Load(t, rulesDir).Craft
	p.Craft = ref
	p.Craft.QRefAttack, p.Craft.CraftBase, p.Craft.CraftGold = paramNum(t, cr+"q_ref_attack"), paramNum(t, cr+"craft_base"), paramNum(t, cr+"craft_gold")
	p.Craft.MinMaterial = paramNum(t, cr+"min_material")
	p.Craft.ReforgeBase = paramNum(t, "param:PROD-REFORGE-RULES-V1/reforge_base")
	p.Craft.ReforgeGold = paramNum(t, "param:PROD-REFORGE-RULES-V1/reforge_gold")
	p.Craft.ReforgeMax = int(ival(t, table(t, "prod/reforge_rules")[0]["attempt_limit"]))
	p.Craft.SalvageBase = paramNum(t, "param:PROD-SALVAGE-RULES-V1/salvage_base")
	p.Craft.UpgradeInputs = paramNum(t, "param:PROD-REFINE-MATERIAL-V1/upgrade_inputs")
	p.Craft.UpgradeGold = paramNum(t, "param:PROD-REFINE-MATERIAL-V1/upgrade_gold")
	if err := p.Validate(); err != nil {
		t.Fatalf("forge.Params from config: %v", err)
	}
	return p
}

// TestD09CFGCHK021: inheritance is same-or-up with 90/80/70% retention, the
// craft product node is the lowest input, teaching gear salvages to 0.
func TestD09CFGCHK021(t *testing.T) {
	want := map[int64]int64{0: 9000, 1: 8000, 2: 7000, 3: 7000, 4: 7000}
	for _, r := range table(t, "prod/inherit_rules") {
		if r["direction"] != "SAME_OR_UP" || ival(t, r["retention"]) != want[ival(t, r["realm_gap"])] {
			t.Errorf("inherit row %v: %v %v", r["id"], r["direction"], r["retention"])
		}
	}
	recipes := table(t, "prod/craft_recipes")
	if len(recipes) != 5*8*3 {
		t.Errorf("%d craft recipes, want 5 realms × 8 slots × 3 input grades", len(recipes))
	}
	for _, r := range recipes {
		if r["output_node"] != "MIN_INPUT" {
			t.Errorf("craft %v output_node %v", r["id"], r["output_node"])
		}
		for g := range obj(r["output_weights"]) {
			if g == "xian" || g == "shen" {
				t.Errorf("craft %v can output %s", r["id"], g)
			}
		}
	}
	for _, r := range table(t, "prod/salvage_rules") {
		if ival(t, r["entitlement_output"]) != 0 {
			t.Errorf("salvage %v entitlement output %v", r["id"], r["entitlement_output"])
		}
	}
}

// TestD09KeysAndIcons: every template, set and unique has its own name key
// and icon resource ID.
func TestD09KeysAndIcons(t *testing.T) {
	keys, icons := map[string]string{}, map[string]string{}
	add := func(m map[string]string, k, owner string) {
		if k == "" {
			t.Errorf("%s: empty key or icon", owner)
			return
		}
		if prev, dup := m[k]; dup {
			t.Errorf("%s and %s share %s", prev, owner, k)
		}
		m[k] = owner
	}
	for _, tb := range []string{"item/equipment_templates", "set/sets", "set/unique_items"} {
		for _, r := range table(t, tb) {
			owner := tb + "/" + str(r["id"])
			add(keys, str(r["display_name_key"]), owner)
			icon := str(r["icon_asset_id"])
			if tb != "item/equipment_templates" {
				icon = iconOf(t, r)
			}
			add(icons, icon, owner)
		}
	}
}

// iconOf reads the icon of a set or unique row: the schema has no icon field
// (ISS-103), so the resource ID is carried in the tags as icon.<id>.
func iconOf(t *testing.T, r map[string]any) string {
	t.Helper()
	for _, tag := range strs(r["tags"]) {
		if v, ok := strings.CutPrefix(tag, "icon."); ok {
			return strings.ToUpper(v)
		}
	}
	return ""
}
