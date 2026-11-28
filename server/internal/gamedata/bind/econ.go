package bind

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Parameter sets of the economy binding.
const (
	taxSet       = "ECO-TAX-RULES-V1"
	valuationSet = "ECO-VALUATION-RULES-V1"
)

// Asset types of valuation_rules.system_min_table.
const (
	assetEquipment = "EQUIPMENT"
	assetSoul      = "SOUL"
	assetMaterial  = "REFINE_MATERIAL"
	assetFragment  = "SOUL_FRAGMENT"
)

// econMissing lists the econ parameters that have no table or parameter set
// in the configuration yet (02_requirements/00 §3, §3.3, §3.4, §9;
// 02_requirements/24 §7.1); econ.Params cannot validate without them.
var econMissing = []string{
	"灵石来源上限与期望（00§3）", "修为账户上限（00§3.3）", "预算账户与任务子账（00§3.4、24§5）", "各境界预计停留时长（00§3.4）",
	"标准奖励向量（00§3.4）", "档位周期参数（00§9、23§7）",
}

func bindEcon(c *bctx) (econ.Params, error) {
	p, err := econPartial(c)
	if err != nil {
		return p, err
	}
	return p, fmt.Errorf("%w: %v", ErrMissingParam, econMissing)
}

// econPartial binds the parts of econ.Params the configuration carries:
// realms, taxes, valuation, vendor price and the normal-monster baseline.
// It does not validate; VendorPrice, Valuation and tax functions only read
// these parts.
func econPartial(c *bctx) (econ.Params, error) {
	p := econ.Params{FormulaVersion: tableVersion(c.src, "eco/valuation_rules")}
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
			return p, err
		}
		id := asString(row["realm_id"])
		p.Realms = append(p.Realms, econ.RealmRow{Realm: build.RealmID(id), Radicand: rad, StdCultivationPerHour: intOf(row, "std_cultivation_per_hour"),
			FirstNode: nodes[id][0], LastNode: nodes[id][1]})
	}
	if err := bindTax(c, &p); err != nil {
		return p, err
	}
	if err := bindValuation(c, &p); err != nil {
		return p, err
	}
	vopt := optParams{res: Resolver{Src: c.src}, set: valuationSet, c: c}
	p.Trade.Vendor = econ.VendorParams{Base: vopt.int("vendor.base", "24§7.1 NPC 回收基数"), Min: vopt.int("vendor.min", "24§7.1 回收下限"),
		Cap: vopt.int("vendor.cap", "24§7.1 回收上限（DEC-2026-044）")}
	bindBaseline(c, &p)
	return p, nil
}

func bindTax(c *bctx, p *econ.Params) error {
	row, err := oneRow(c.src, "eco/tax_rules")
	if err != nil {
		return err
	}
	r := rowReader{res: Resolver{Src: c.src}, row: row}
	ref := "param:" + taxSet + "/"
	t := econ.TaxParams{
		TradeRate: num.BPS(r.ref("trade_tax", "rate_bps_ref")), TradeMin: r.ref("trade_tax", "min_tax_ref"),
		TransferRate: num.BPS(r.ref("transfer_tax", "rate_bps_ref")), TransferMin: r.ref("transfer_tax", "min_tax_ref"),
		RegionRate: num.BPS(r.intRef(ref + "region_tax.rate_bps")), RegionMin: r.intRef(ref + "region_tax.min_tax"),
		RegionRightValid: num.Millis(r.millisRef(ref + "region_tax.right_valid_ms")),
	}
	shares, err := r.res.Ints(ref + "region_tax.guild_share_bps")
	if err != nil {
		return err
	}
	for _, s := range shares {
		t.GuildShareByCount = append(t.GuildShareByCount, num.BPS(s))
	}
	p.Trade.Tax = t
	return r.err
}

func bindValuation(c *bctx, p *econ.Params) error {
	row, err := oneRow(c.src, "eco/valuation_rules")
	if err != nil {
		return err
	}
	r := rowReader{res: Resolver{Src: c.src}, row: row}
	v := econ.ValuationParams{}
	for _, raw := range asList(row["system_min_table"]) {
		m := asMap(raw)
		g := build.Grade(asString(m["quality_id"]))
		amt := r.intRef(asString(m["base_ref"]))
		switch asString(m["asset_type"]) {
		case assetEquipment:
			v.Equipment = append(v.Equipment, econ.GradeAmount{Grade: g, Amount: amt})
		case assetSoul:
			v.Soul = append(v.Soul, econ.GradeAmount{Grade: g, Amount: amt})
		case assetMaterial:
			v.MaterialBase = amt
		case assetFragment:
			v.SoulFragment = amt
		}
	}
	setRef := r.refStr("equipment_multipliers", "set_or_unique_ref")
	v.SetOrUniqueMult = r.intRef(setRef)
	v.TopAptitudeMult = r.ref("equipment_multipliers", "top_aptitude_ref")
	v.NaturalLimitMult = r.ref("equipment_multipliers", "natural_limit_ref")
	v.EnhanceInvestShare = num.BPS(r.ref("equipment_multipliers", "enhance_invest_share_ref"))
	v.TopAptitudeMin = num.BPS(r.intRef(r.sibling(setRef, "mult.top_aptitude_min_bps")))
	v.NaturalLimitMin = num.BPS(r.intRef(r.sibling(setRef, "mult.natural_limit_min_bps")))
	p.Trade.Valuation = v
	return r.err
}

func bindBaseline(c *bctx, p *econ.Params) {
	res := Resolver{Src: c.src}
	b := econ.BaselineParams{}
	b.KillsPerHour, _ = res.Int("param:REALM-CULTIVATION-SOURCES-V1/kills_per_std_hour")
	lopt := optParams{res: res, set: lootSet, c: c}
	b.StoneMin, b.StoneMax = lopt.int("stone_base_min", "11§4"), lopt.int("stone_base_max", "11§4")
	eq, _ := res.Int("param:" + lootSet + "/normal.equip_bps")
	mat, _ := res.Int("param:" + lootSet + "/normal.material_bps")
	sl, _ := res.Int("param:" + lootSet + "/normal.soul_bps")
	b.EquipDrop, b.MaterialDrop, b.SoulDrop = num.BPS(eq), num.BPS(mat), num.BPS(sl)
	for _, q := range c.src.ActiveRows("loot/quality_pools") {
		if asString(field(q, "pool_source", "source_type")) != poolDefaultSource {
			continue
		}
		w := asMap(q["quality_weights"])
		for _, g := range rowsByInt(c.src, "item/qualities", "order") {
			if x, _ := w[asString(g["id"])].(int64); x > 0 {
				b.EquipGrades = append(b.EquipGrades, econ.GradeShare{Grade: build.Grade(asString(g["id"])), Share: num.BPS(x)})
			}
		}
	}
	p.Trade.Baseline = b
}
