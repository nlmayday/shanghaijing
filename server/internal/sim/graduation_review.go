package sim

import (
	"fmt"
	"math"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// ReviewKV is one number of a review conclusion.
type ReviewKV struct {
	Key, Unit string
	Value     float64
}

// ReviewConclusion is one P0-G08 review item: scope, inputs, result
// numbers, whether the design target holds and a recommendation. It goes
// to the coordinator; nothing here changes the configuration.
type ReviewConclusion struct {
	ID, ReportID, Scope string
	Inputs, Results     []ReviewKV
	Meets               bool
	Recommendation      string
}

// SetChanceMultipliers are tried, in order, for the set replacement rate a
// review item would need to meet its P50.
var SetChanceMultipliers = []int64{1, 2, 3, 5, 8, 13, 20}

type gridRow struct {
	elite, trade, raid int64
	res                CycleResult
}

// setReview is the runs behind one set review item.
type setReview struct {
	band     build.Band
	base     CycleResult
	grid     []gridRow
	raid     []gridRow
	needMult int64 // 0: none of SetChanceMultipliers is enough
	needP50  float64
	lastBPS  int64 // highest set replacement rate tried
	lastP50  float64
	chars    int64
}

type gradReview struct{ g2, g3 setReview }

// gradReviewRuns runs the two set review items with the base scenario,
// the elite × trade grid, the weekly team-boss cap (G3) and the search for
// the set replacement rate that would meet the P50.
func gradReviewRuns(in GraduationInput) (gradReview, error) {
	var out gradReview
	for _, b := range []build.Band{build.BandG2, build.BandG3} {
		r, err := runSetReview(in, b)
		if err != nil {
			return out, err
		}
		if b == build.BandG2 {
			out.g2 = r
		} else {
			out.g3 = r
		}
	}
	return out, nil
}

func runSetReview(in GraduationInput, b build.Band) (setReview, error) {
	bd, err := in.band(b)
	if err != nil {
		return setReview{}, err
	}
	tg := GradTarget{Band: b, Realm: bd.JudgeRealm, Kind: TargetSet}
	sub := subInput(in)
	one := func(in GraduationInput, sc GradScenario) (CycleResult, error) {
		res, err := GraduationCycles(in, sc, []GradTarget{tg})
		if err != nil {
			return CycleResult{}, err
		}
		return res[0], nil
	}
	rv := setReview{band: b, chars: sub.Characters}
	if rv.base, err = one(in, BaseGradScenario()); err != nil {
		return rv, err
	}
	for _, e := range GradElitePerHour {
		for _, t := range GradTradeBPS {
			sc := BaseGradScenario()
			sc.ElitePerKiloHour, sc.TradeBPS = e, t
			res, err := one(sub, sc)
			if err != nil {
				return rv, err
			}
			rv.grid = append(rv.grid, gridRow{elite: e, trade: t, res: res})
		}
	}
	if b == build.BandG3 {
		cap := in.Caps.WeeklyTeamBoss
		for _, c := range []int64{0, cap, 2 * cap, 4 * cap} {
			sc := BaseGradScenario()
			sc.RaidWeeklyCap = c
			res, err := one(sub, sc)
			if err != nil {
				return rv, err
			}
			rv.raid = append(rv.raid, gridRow{raid: c, res: res})
		}
	}
	return rv, rv.searchSetChance(in, sub, one)
}

func (rv *setReview) searchSetChance(in, sub GraduationInput, one func(GraduationInput, GradScenario) (CycleResult, error)) error {
	base := int64(in.Loot.Replace.SetChance)
	for _, m := range SetChanceMultipliers {
		sc := BaseGradScenario()
		sc.SetChanceBPS = min(base*m, 10_000)
		res, err := one(sub, sc)
		if err != nil {
			return err
		}
		rv.lastBPS, rv.lastP50 = sc.SetChanceBPS, res.Hours.P50
		if res.Hours.P50 <= res.TargetP50 {
			rv.needMult, rv.needP50 = m, res.Hours.P50
			return nil
		}
		if sc.SetChanceBPS == 10_000 {
			return nil
		}
	}
	return nil
}

func (g gradReview) sections() []Section {
	return []Section{g.g2.gridSection("G2 四件套 30 小时可达性（精英频次 × 交易参与率，只判套装条件）"),
		g.g3.gridSection("G3 六件套周期（精英频次 × 交易参与率，只判套装条件）"), g.g3.raidSection()}
}

func (rv setReview) gridSection(title string) Section {
	s := Section{Title: fmt.Sprintf("%s，%d 名虚拟角色", title, rv.chars), Columns: []string{"elite_per_hour", "trade", "p10", "p50", "p90", "reached_by_target_p50", "meets"}}
	for _, g := range rv.grid {
		s.Rows = append(s.Rows, []string{f64(float64(g.elite) / 1000), pctText(g.trade), fmtH(g.res.Hours.P10), fmtH(g.res.Hours.P50), fmtH(g.res.Hours.P90),
			fmtR(g.res.ByTargetP50), fmt.Sprint(VerdictOf(g.res) == VerdictPass)})
	}
	return s
}

func (rv setReview) raidSection() Section {
	s := Section{Title: "团队首领每周次数上限对 G3 六件套的影响（基准场景其余不变）", Columns: []string{"weekly_cap", "p10", "p50", "p90", "raid_share"}}
	for _, g := range rv.raid {
		s.Rows = append(s.Rows, []string{i64(g.raid), fmtH(g.res.Hours.P10), fmtH(g.res.Hours.P50), fmtH(g.res.Hours.P90), fmtR(g.res.Sources[srcNames[srcRaid]])})
	}
	return s
}

func (g gradReview) conclusions(in GraduationInput) []ReviewConclusion {
	return []ReviewConclusion{g.g2.conclusion(in, reviewG2FourSet), g.g3.conclusion(in, reviewG3SixSet)}
}

func (rv setReview) conclusion(in GraduationInput, id string) ReviewConclusion {
	sc := BaseGradScenario()
	c := ReviewConclusion{ID: id, ReportID: gradReportName, Meets: VerdictOf(rv.base) == VerdictPass}
	what := "金丹层同一可用套装 4 个部位（含等效散件，至少 2 件真套装件）"
	if rv.band == build.BandG3 {
		what = "化神层门派 6 件套或 4+3/4+2（含等效散件，至少 4 件真套装件）"
	}
	c.Scope = fmt.Sprintf("从进入%s起累计有效小时，只判%s（不含强化、宝品槽数、词条与兽魂）；基准场景见报告头，市场为简化撮合；目标为主数值表§5 的 %s P50/P90。",
		rv.base.Target.Realm, what, rv.band)
	c.Inputs = []ReviewKV{{"set_replace_rate_bps", "bps", float64(in.Loot.Replace.SetChance)}, {"elite_per_hour", "per_hour", float64(sc.ElitePerKiloHour) / 1000},
		{"cave_boss_per_hour", "per_hour", float64(sc.CavePerKiloHour) / 1000}, {"region_boss_per_hour", "per_hour", float64(sc.RegionPerKiloHour) / 1000},
		{"trade_participation", "ratio", bpsF(sc.TradeBPS)}, {"market_fill", "ratio", bpsF(sc.MarketFillBPS)},
		{"weekly_team_boss_cap", "count", float64(in.Caps.WeeklyTeamBoss)}, {"target_p50", "effective_hours", rv.base.TargetP50}, {"target_p90", "effective_hours", rv.base.TargetP90}}
	c.Results = []ReviewKV{{"p10", "effective_hours", capped(rv.base.Hours.P10, rv.base.CapHours)}, {"p50", "effective_hours", capped(rv.base.Hours.P50, rv.base.CapHours)},
		{"p90", "effective_hours", capped(rv.base.Hours.P90, rv.base.CapHours)}, {"reached_by_target_p50", "ratio", rv.base.ByTargetP50}, {"reached_by_cap", "ratio", rv.base.Reached}}
	for _, g := range rv.grid {
		c.Results = append(c.Results, ReviewKV{fmt.Sprintf("p50.elite_%s.trade_%d", f64(float64(g.elite)/1000), g.trade/100), "effective_hours", capped(g.res.Hours.P50, g.res.CapHours)})
	}
	for _, g := range rv.raid {
		c.Results = append(c.Results, ReviewKV{fmt.Sprintf("p50.weekly_cap_%d", g.raid), "effective_hours", capped(g.res.Hours.P50, g.res.CapHours)})
	}
	c.Results = append(c.Results, ReviewKV{"set_replace_multiplier_needed", "ratio", float64(rv.needMult)},
		ReviewKV{"set_replace_bps_max_tried", "bps", float64(rv.lastBPS)}, ReviewKV{"p50.at_max_tried", "effective_hours", capped(rv.lastP50, rv.base.CapHours)})
	c.Recommendation = rv.recommend(in)
	return c
}

// capped reports "not reached" as the cap so the number stays finite.
func capped(v, cap float64) float64 {
	if math.IsInf(v, 1) {
		return cap
	}
	return v
}

func (rv setReview) recommend(in GraduationInput) string {
	best := rv.base
	for _, g := range rv.grid {
		if g.res.Hours.P50 < best.Hours.P50 {
			best = g.res
		}
	}
	s := fmt.Sprintf("基准场景 P50 %s / P90 %s 小时，目标 %s / %s；网格内最好（精英 4 只/小时、交易 80%%）P50 %s 小时。", fmtH(rv.base.Hours.P50), fmtH(rv.base.Hours.P90),
		fmtH(rv.base.TargetP50), fmtH(rv.base.TargetP90), fmtH(best.Hours.P50))
	if VerdictOf(rv.base) == VerdictPass {
		return s + "维持现有参数。"
	}
	if rv.needMult > 0 {
		s += fmt.Sprintf("套装替换率提高到约 %d 倍（%d bps）时 P50 为 %s 小时。", rv.needMult, min(int64(in.Loot.Replace.SetChance)*rv.needMult, 10_000), fmtH(rv.needP50))
	} else {
		s += fmt.Sprintf("套装替换率提高到 %d bps 时 P50 仍为 %s 小时，单靠替换率不够：精英及以上的宝品条件概率与遭遇频次才是瓶颈。", rv.lastBPS, fmtH(rv.lastP50))
	}
	return s + "请主持人裁决：提高对应境界精英及以上的套装替换率或套装来源数、放宽为“等效散件”判定、或调整目标周期；不得用暗保底修补（23§10）。"
}

// GraduationReviews returns the two P0-G08 review conclusions of
// shj-sim graduation (G2 four-piece, G3 six-piece).
func GraduationReviews(in GraduationInput) ([]ReviewConclusion, error) {
	rv, err := gradReviewRuns(in)
	if err != nil {
		return nil, err
	}
	return rv.conclusions(in), nil
}
