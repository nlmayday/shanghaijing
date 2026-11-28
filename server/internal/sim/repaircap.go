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
// that must pass at this cave (the cave's minimum qualifying grade).
type RepairCapRow struct {
	soul.RepairCapRow
	Bound bool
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
		out = append(out, RepairCapRow{RepairCapRow: r, Bound: bound})
	}
	return out, nil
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
	r.Notes = append(r.Notes, "口径：一次维修单位成本（灵石 + 碎片 × 碎片估值）÷（上限比例 × 洞天野生魂掉落率 × ceil(估值 × r_soul)），比值大于 1 为超上限（24§5，soul.RepairCapCheck）。绑定魂只核对以该品阶为最低资格的洞天（灵品玄级、宝品地级）。")
	rows, err := RepairCapRows(in, 1)
	if err != nil {
		return r, err
	}
	main := Section{Title: "维修上限比值（系统最低估值）", Columns: []string{"row", "grade", "tier", "realm", "unit_cost", "half_loss", "ratio", "over", "bound", "market_multiple_needed"}}
	for _, x := range rows {
		main.Rows = append(main.Rows, []string{fmt.Sprintf("%s %s %s", x.Grade, x.RiskTier, x.Realm), string(x.Grade), x.RiskTier, string(x.Realm),
			i64(x.Cost), strconv.FormatFloat(x.HalfLoss.Float64(), 'f', -1, 64), bpsRatio(x.RatioBPS), strconv.FormatBool(x.Over), strconv.FormatBool(x.Bound), bpsRatio(x.RatioBPS)})
		if x.Bound && x.Over {
			r.Review = append(r.Review, fmt.Sprintf("绑定 %s 魂在 %s 级洞天（%s）超上限：比值 %s，须改维修参数", x.Grade, x.RiskTier, x.Realm, bpsRatio(x.RatioBPS)))
		}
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
	s := Section{Title: "假设市价下超上限的格子数（野生凡品魂 / 全部）", Columns: []string{"market_multiple", "wild_fan_over", "all_over", "rows"}}
	for _, m := range append([]int64{1}, MarketMultiples...) {
		rows, err := RepairCapRows(in, m)
		if err != nil {
			return s, err
		}
		var fan, all int
		for _, x := range rows {
			if x.Over {
				all++
				if x.Grade == "fan" {
					fan++
				}
			}
		}
		s.Rows = append(s.Rows, []string{"×" + i64(m), strconv.Itoa(fan), strconv.Itoa(all), strconv.Itoa(len(rows))})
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
	return []string{fmt.Sprintf("野生凡品魂维修成本最高为上限的 %s 倍（系统最低估值口径）：不满足 24§5 的“维修不超过条件损失期望的一半”。建议交主持人裁决：凡品野生魂改为不可维修或单列维修价，或接受按市价口径核对（市价需达系统最低估值的 %s 倍）。", bpsRatio(worst), bpsRatio(worst))}
}

func bpsRatio(bps int64) string {
	return strconv.FormatFloat(float64(bps)/10000, 'f', -1, 64)
}
