package sim

import (
	"fmt"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/soul"
)

// MarketMultiples are the assumed market prices of the repair-cap report,
// as multiples of the system minimum soul valuation. They are a report
// scenario (24 §5 asks for "若干假设市价"), not a game value.
var MarketMultiples = []int64{2, 3, 5, 6, 10}

// RepairCapInput is what shj-sim repair-cap reads from the configuration:
// the soul repair rule, the system minimum valuation and fragment value
// (11 §7.6) and the cave risk tiers (08 §16, 24 §5).
type RepairCapInput struct {
	Soul          soul.Params
	Valuation     map[build.Grade]int64
	FragmentValue int64
	Caves         []bind.CaveSoulRisk
}

// NewRepairCapInput collects the inputs from the bound packages and the
// snapshot.
func NewRepairCapInput(b bind.Bundle, src bind.Source) (RepairCapInput, error) {
	if err := b.Err(bind.Soul); err != nil {
		return RepairCapInput{}, err
	}
	if err := b.Err(bind.Econ); err != nil {
		return RepairCapInput{}, err
	}
	caves, err := bind.CaveSoulRisks(src)
	if err != nil {
		return RepairCapInput{}, err
	}
	v := b.Econ.Params.Trade.Valuation
	in := RepairCapInput{Soul: b.Soul.Params, Valuation: map[build.Grade]int64{}, FragmentValue: v.SoulFragment, Caves: caves}
	for _, g := range v.Soul {
		in.Valuation[g.Grade] = g.Amount
	}
	return in, nil
}

// RepairCapRow is a rules row plus whether the grade is the bound soul
// that must pass at this cave (the cave's minimum qualifying grade), and
// the cost actually charged once the cap applies (DEC-2026-088):
// fragments valued first, then spirit stone, the rest waived.
type RepairCapRow struct {
	soul.RepairCapRow
	Bound           bool
	UnitCap         int64 // floor(cap ratio × drop rate × ceil(valuation × r_soul))
	CappedFragments int64
	CappedStone     int64
	CappedCost      int64 // CappedStone + CappedFragments × fragment value
	CappedOver      bool
}

// RepairCapRows runs soul.RepairCapCheck with every valuation at mult × the
// system minimum (mult 1 is the system minimum itself).
func RepairCapRows(in RepairCapInput, mult int64) ([]RepairCapRow, error) {
	if mult < 1 {
		return nil, fmt.Errorf("sim: market multiple %d", mult)
	}
	ci := soul.RepairCapInput{Valuation: map[build.Grade]int64{}, DropRate: map[string]num.BPS{}, FragmentValue: in.FragmentValue}
	minGrade := map[string]build.Grade{}
	for g, v := range in.Valuation {
		ci.Valuation[g] = v * mult
	}
	for _, c := range in.Caves {
		ci.DropRate[c.Tier] = c.DropRate
		minGrade[c.Tier] = c.MinGrade
	}
	rows, err := soul.RepairCapCheck(in.Soul, ci)
	if err != nil {
		return nil, err
	}
	out := make([]RepairCapRow, 0, len(rows))
	for _, r := range rows {
		bound := minGrade[r.RiskTier] == r.Grade && fusedGrade(in.Soul, r.Grade)
		row, err := cappedRow(in, ci, RepairCapRow{RepairCapRow: r, Bound: bound})
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, nil
}

// cappedRow prices one repair unit of the row's soul with
// soul.CappedRepairCost and checks the charged cost against the cap
// fraction itself (not only the rounded-down cap).
func cappedRow(in RepairCapInput, ci soul.RepairCapInput, row RepairCapRow) (RepairCapRow, error) {
	r := in.Soul.Craft.Repair
	inst := build.SoulInstance{Grade: row.Grade, SoulRealm: row.Realm, Compatibility: r.Cap - r.PointsPerUnit}
	basis := soul.RepairCapBasis{Valuation: ci.Valuation[row.Grade], DropRate: ci.DropRate[row.RiskTier], FragmentValue: in.FragmentValue}
	c, err := soul.CappedRepairCost(in.Soul, inst, soul.CategoryWild, r.PointsPerUnit, basis)
	if err != nil {
		return row, err
	}
	row.UnitCap, row.CappedFragments, row.CappedStone = c.UnitCap, c.Fragments, c.SpiritStone
	row.CappedCost = c.SpiritStone + c.Fragments*in.FragmentValue
	row.CappedOver = row.CappedCost*row.HalfLoss.Den > row.HalfLoss.Num
	return row, nil
}

// fusedGrade reports whether fusion yields grade g: bound souls are the
// fused ones (soul_craft_rules fuse outputs; 24 §5).
func fusedGrade(p soul.Params, g build.Grade) bool {
	for _, f := range p.Craft.Fuse {
		if f.To == g {
			return true
		}
	}
	return false
}

// RepairCap is shj-sim repair-cap (P0-D13; P0-G08 待核项“野生凡品魂的维修
// 上限”): the cost of one repair unit against the cap ratio of the
// conditional soul-loss expectation, at the system minimum valuation and at
// assumed market prices.
func RepairCap(in RepairCapInput) (Report, error) {
	r := Report{Command: "repair-cap"}
	r.Notes = append(r.Notes, "口径：一次维修单位成本（灵石 + 碎片 × 碎片估值）÷（上限比例 × 洞天野生魂掉落率 × ceil(估值 × r_soul)），比值大于 1 为按价目超上限（24§5，soul.RepairCapCheck）。绑定魂只核对以该品阶为最低资格的洞天（灵品玄级、宝品地级）。",
		"封顶（DEC-2026-088，soul.CappedRepairCost）：每档（10 点契合度）实际花费 = min(SOUL-REPAIR-V1 价目, 维修上限)，上限向下取整到灵石；碎片按估值折算先占上限（只收整份），余下的额度收灵石，超出免收。capped_cost 为实收折算值，capped_over 核对实收是否超过未取整的上限。“每档封顶”是对 24§5“恢复 10 点契合度的总成本”的落实，一次维修多档时逐档封顶。")
	rows, err := RepairCapRows(in, 1)
	if err != nil {
		return r, err
	}
	main := Section{Title: "维修上限比值（系统最低估值）", Columns: []string{"row", "grade", "tier", "realm", "unit_cost", "half_loss", "ratio", "over", "bound",
		"unit_cap", "capped_fragments", "capped_stone", "capped_cost", "capped_over"}}
	var capped, over int
	for _, x := range rows {
		main.Rows = append(main.Rows, []string{fmt.Sprintf("%s %s %s", x.Grade, x.RiskTier, x.Realm), string(x.Grade), x.RiskTier, string(x.Realm),
			i64(x.Cost), strconv.FormatFloat(x.HalfLoss.Float64(), 'f', -1, 64), bpsRatio(x.RatioBPS), strconv.FormatBool(x.Over), strconv.FormatBool(x.Bound),
			i64(x.UnitCap), i64(x.CappedFragments), i64(x.CappedStone), i64(x.CappedCost), strconv.FormatBool(x.CappedOver)})
		if x.CappedCost < x.Cost {
			capped++
		}
		if x.CappedOver {
			over++
			r.Review = append(r.Review, fmt.Sprintf("%s 魂在 %s 级洞天（%s）封顶后仍超上限：实收 %d，上限 %s", x.Grade, x.RiskTier, x.Realm, x.CappedCost, strconv.FormatFloat(x.HalfLoss.Float64(), 'f', -1, 64)))
		}
	}
	if over == 0 {
		r.Review = append(r.Review, fmt.Sprintf("封顶后无格子超限：%d 个格子中 %d 个按价目超上限、被封顶（实收为上限内的碎片与灵石），其余按价目收取。", len(rows), capped))
	}
	market, err := marketSection(in)
	if err != nil {
		return r, err
	}
	r.Sections = []Section{main, market}
	r.Review = append(r.Review, wildFanReview(rows)...)
	return r, nil
}

func marketSection(in RepairCapInput) (Section, error) {
	s := Section{Title: "假设市价下超上限的格子数（野生凡品魂 / 全部）", Columns: []string{"market_multiple", "wild_fan_over", "all_over", "rows", "capped_over"}}
	for _, m := range append([]int64{1}, MarketMultiples...) {
		rows, err := RepairCapRows(in, m)
		if err != nil {
			return s, err
		}
		var fan, all, capOver int
		for _, x := range rows {
			if x.CappedOver {
				capOver++
			}
			if x.Over {
				all++
				if x.Grade == "fan" {
					fan++
				}
			}
		}
		s.Rows = append(s.Rows, []string{"×" + i64(m), strconv.Itoa(fan), strconv.Itoa(all), strconv.Itoa(len(rows)), strconv.Itoa(capOver)})
	}
	return s, nil
}

func wildFanReview(rows []RepairCapRow) []string {
	worst := int64(0)
	for _, x := range rows {
		if x.Grade == "fan" && x.RatioBPS > worst {
			worst = x.RatioBPS
		}
	}
	if worst <= 10000 {
		return nil
	}
	return []string{fmt.Sprintf("野生凡品魂按价目最高为上限的 %s 倍（系统最低估值口径），按 DEC-2026-088 封顶收取，超出部分免收；市价达系统最低估值的 %s 倍时价目本身不超限。", bpsRatio(worst), bpsRatio(worst))}
}

func bpsRatio(bps int64) string {
	return strconv.FormatFloat(float64(bps)/10000, 'f', -1, 64)
}
