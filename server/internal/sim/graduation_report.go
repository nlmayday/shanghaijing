package sim

import (
	"fmt"
	"math"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// Verdict of a band against its target (00 §5).
type Verdict string

// Verdicts: within P50 and P90; P90 over; P50 over.
const (
	VerdictPass     Verdict = "PASS"
	VerdictP90Over  Verdict = "P90_OVER"
	VerdictP50Over  Verdict = "P50_OVER"
	gradReportName          = "shj-sim graduation"
	reviewG2FourSet         = "g2-four-set"
	reviewG3SixSet          = "g3-six-set"
)

// VerdictOf compares a result with its target.
func VerdictOf(c CycleResult) Verdict {
	switch {
	case c.Hours.P50 > c.TargetP50:
		return VerdictP50Over
	case c.Hours.P90 > c.TargetP90:
		return VerdictP90Over
	}
	return VerdictPass
}

// Flow is one resource's per-character flow until a band is reached.
type Flow struct {
	Resource                         string
	Minted, Consumed, Net, MarketPay float64
}

// Flows are the stone and material flows of a result: new stone at the
// realm's budget (800r per effective hour, 00 §10) and usable material at
// the expected flow (00 §4) over the mean hours of the characters that
// reached the band; consumed are the enhancement cost and the market tax.
func Flows(in GraduationInput, c CycleResult) ([]Flow, error) {
	rr, err := econRealm(in.Econ, c.Target.Realm)
	if err != nil {
		return nil, err
	}
	h := c.MeanHours
	if h == 0 {
		h = c.CapHours
	}
	cy := in.Econ.Cycle
	r := math.Sqrt(float64(rr.Radicand))
	stone := Flow{Resource: "spirit_stone", Minted: float64(cy.StoneBudget) * r * h, Consumed: float64(c.Stone) + c.MeanTax, MarketPay: c.MeanSpend}
	mat := Flow{Resource: "material", Minted: float64(cy.MaterialExpected) * h, Consumed: float64(c.Materials)}
	stone.Net, mat.Net = stone.Minted-stone.Consumed, mat.Minted-mat.Consumed
	return []Flow{stone, mat}, nil
}

// DiffRow is one metric before and after an override (BG-10).
type DiffRow struct {
	Metric, Unit  string
	Before, After float64
}

// GraduationDiff runs the scenario on both inputs and lists every band's
// P50, P90 and flows side by side.
func GraduationDiff(base, alt GraduationInput, sc GradScenario) ([]DiffRow, error) {
	targets, err := base.Targets()
	if err != nil {
		return nil, err
	}
	b, err := GraduationCycles(base, sc, targets)
	if err != nil {
		return nil, err
	}
	a, err := GraduationCycles(alt, sc, targets)
	if err != nil {
		return nil, err
	}
	var out []DiffRow
	for i := range b {
		name := b[i].Target.name()
		out = append(out, DiffRow{name + ".p50_hours", "effective_hours", b[i].Hours.P50, a[i].Hours.P50},
			DiffRow{name + ".p90_hours", "effective_hours", b[i].Hours.P90, a[i].Hours.P90})
		fb, err := Flows(base, b[i])
		if err != nil {
			return nil, err
		}
		fa, err := Flows(alt, a[i])
		if err != nil {
			return nil, err
		}
		for k := range fb {
			out = append(out, DiffRow{name + "." + fb[k].Resource + ".minted", fb[k].Resource, fb[k].Minted, fa[k].Minted},
				DiffRow{name + "." + fb[k].Resource + ".consumed", fb[k].Resource, fb[k].Consumed, fa[k].Consumed})
		}
	}
	return out, nil
}

// Graduation is shj-sim graduation (P0-D14; 23 §7, §10; 00 §5, §9 item 4;
// P0-G07, P0-G08).
func Graduation(in GraduationInput) (Report, error) {
	return GraduationWithBase(in, nil)
}

// GraduationWithBase is Graduation plus, when base is given (the run has
// overrides), the before-and-after list of BG-10.
func GraduationWithBase(in GraduationInput, base *GraduationInput) (Report, error) {
	r := Report{Command: "graduation", Notes: gradNotes(in)}
	targets, err := in.Targets()
	if err != nil {
		return r, err
	}
	sc := BaseGradScenario()
	res, err := GraduationCycles(in, sc, targets)
	if err != nil {
		return r, err
	}
	secs, review, err := baseSections(in, sc, res)
	if err != nil {
		return r, err
	}
	r.Sections, r.Review = secs, review
	sens, err := sensitivitySections(in, targets)
	if err != nil {
		return r, err
	}
	r.Sections = append(r.Sections, sens...)
	rv, err := gradReviewRuns(in)
	if err != nil {
		return r, err
	}
	r.Sections = append(r.Sections, rv.sections()...)
	for _, it := range rv.conclusions(in) {
		r.Review = append(r.Review, fmt.Sprintf("P0-G08 %s：%s 建议：%s", it.ID, verdictText(it.Meets), it.Recommendation))
	}
	if base != nil {
		rows, err := GraduationDiff(*base, in, sc)
		if err != nil {
			return r, err
		}
		r.Sections = append(r.Sections, diffSection(rows))
	}
	return r, nil
}

func verdictText(ok bool) string {
	if ok {
		return "满足设计目标。"
	}
	return "不满足设计目标。"
}

func gradNotes(in GraduationInput) []string {
	sc := BaseGradScenario()
	n := in.Characters
	if n <= 0 {
		n = DefaultGradCharacters
	}
	return []string{
		fmt.Sprintf("基准场景 %d 名虚拟角色：每天 %s 有效小时、固定队、交易参与率 %s、自动战斗 %s、四门派人口均等；每有效小时普通怪 %d 只（ECO-CYCLE-V1），精英 %s 只（00§3.3 每小时 1 只精英等价）、洞天首领 %s 次、区域妖王 %s 次（固定队）；团队首领按每周合格次数上限（weekly_rare_reward_cap）均匀落在每周有效小时内。",
			n, f64(float64(sc.DailyMilliHours)/1000), pctText(sc.TradeBPS), pctText(sc.AutoShareBPS), in.Econ.Cycle.KillsPerHour,
			f64(float64(sc.ElitePerKiloHour)/1000), f64(float64(sc.CavePerKiloHour)/1000), f64(float64(sc.RegionPerKiloHour)/1000)),
		"掉落：每次装备抽取的部位、门派、物品等级、品阶与套装/唯一替换按 loot.Params 与 loot.GradePool 精确展开（与 loot.ResolveDeath 抽样对照测试一致）；首领共享池按 COMBAT-MATRIX-V1 的参与人数平分；自动战斗击杀按 auto_equip_draw_bps 折算且不进替换（10§10.3）。洞天首领在 G1/G2/G3 分别按黄/玄/地级品阶池；套装来源行挂在洞天首领原型 m307/m407/m507（DEC-2026-093，CAVE-BOSS-* 待 ISS-108）。",
		fmt.Sprintf("市场简化撮合：交易参与者另有一路市场供给，强度为自掉 × 参与率 × 成交率 %s，物品与自掉同分布；武器与门派套装按“其他门派人口出售给本门派”的比例 (1−w)/(C·w) 换算为本门派可用件，来源没有本门派对应件时不成交；只买改进判定所用候选件的件，按系统最低估值成交并计市场税（11§7.4、§7.6）。", pctText(sc.MarketFillBPS)),
		"判定（DEC-2026-099：与 graduation-conds 同一份判定 band.Stock）：build_band 六条件——套装（G2 合法 4 件、G3 6 件或 4+2，等效散件顶替，真套装件 G2 ≥ 1、G3 ≥ 4，DEC-2026-093、095、097）、品阶槽数、资质下限（只判非套装件，G3 关键四槽 1.20）、合格词条数、强化（F_G 固定小时）、兽魂（天然掉落，3 合 1 不计成本）；八槽一件一槽联合判定。每件掉落另抽资质与合格词条（07§5、§7.3）。G1 炼气计主线教学装门派武器、道袍（同品阶掉落抽资质与词条）。达成小时取装备、强化、兽魂三者的较晚者；唯一装备只报告首件到达时间；打造补位未纳入。来源与卡槽统计取达成时判定所用的八件。",
		fmt.Sprintf("未在 %s × 目标 P50 小时内达成的角色记为“> 上限”，计入分位数。", f64(gradCapFactor)),
	}
}

func pctText(bps int64) string { return f64(float64(bps)/100) + "%" }

// fmtH prints hours, "> 上限" for not reached.
func fmtH(v float64) string {
	if math.IsInf(v, 1) {
		return "> 上限"
	}
	return fmt.Sprintf("%.2f", v)
}

func fmtR(v float64) string { return fmt.Sprintf("%.4f", v) }

func baseSections(in GraduationInput, sc GradScenario, res []CycleResult) ([]Section, []string, error) {
	cyc := Section{Title: "档位周期（基准场景，有效小时）", Columns: []string{"band", "realm", "p10", "p50", "p90", "p99", "target_p50", "target_p90", "p50_days", "reached", "verdict"}}
	enh := Section{Title: "强化有效时间占比（00§9 第 4 条，F_G 口径；判定分母取 max(仿真 P50, 00§5 目标 P50)，DEC-2026-099、102）", Columns: []string{"band", "realm", "audit_node", "materials", "enhance_hours", "share_design_p50", "share_sim_p50", "share_p90_conservative", "redline", "design_within", "share_sim_verdict", "material_bound"}}
	src := Section{Title: "来源占比（计入达成的物品，对照 23§7.4 路径）", Columns: []string{"band", "realm", "source", "path", "share"}}
	slot := Section{Title: "卡槽（每部位计入件的到达 P50 与最后完成占比）", Columns: []string{"band", "realm", "slot", "p50_hours", "last_share"}}
	flow := Section{Title: "资源流量（每角色，达成时）", Columns: []string{"band", "realm", "resource", "minted", "consumed", "net", "market_purchase"}}
	var review []string
	for _, c := range res {
		b, rl := string(c.Target.Band), string(c.Target.Realm)
		v := VerdictOf(c)
		cyc.Rows = append(cyc.Rows, []string{b, rl, fmtH(c.Hours.P10), fmtH(c.Hours.P50), fmtH(c.Hours.P90), fmtH(c.Hours.P99), fmtH(c.TargetP50), fmtH(c.TargetP90),
			fmtH(c.Hours.P50 * 1000 / float64(sc.DailyMilliHours)), fmtR(c.Reached), string(v)})
		if v != VerdictPass {
			review = append(review, fmt.Sprintf("%s %s 周期超出目标：P50 %s / P90 %s 小时，目标 %s / %s（%s）。", b, rl, fmtH(c.Hours.P50), fmtH(c.Hours.P90), fmtH(c.TargetP50), fmtH(c.TargetP90), v))
		}
		enh.Rows = append(enh.Rows, []string{b, rl, i64(int64(c.AuditNode)), i64(c.Materials), fmtR(c.EnhanceHours), fmtR(c.ShareDesign), fmtR(c.ShareSim), fmtR(c.ShareP90Cons),
			fmtR(c.ShareMin) + "–" + fmtR(c.ShareMax), fmt.Sprint(c.ShareWithin), shareVerdict(c), fmtR(c.MaterialBound)})
		if !c.ShareSimWithin {
			review = append(review, fmt.Sprintf("%s %s 强化占比（分母 max(仿真 P50, 目标 P50)）%s 不在红线 %s–%s 内，%s（DEC-2026-099、102，不调数）。", b, rl, fmtR(c.ShareSim), fmtR(c.ShareMin), fmtR(c.ShareMax), shareVerdictPending))
		}
		for k := range nSrc {
			if s, ok := c.Sources[srcNames[k]]; ok {
				src.Rows = append(src.Rows, []string{b, rl, srcNames[k], SourceCategories[k], fmtR(s)})
			}
		}
		for _, s := range c.Slots {
			slot.Rows = append(slot.Rows, []string{b, rl, string(s.Slot), fmtH(s.P50), fmtR(s.LastShare)})
		}
		if c.MaterialBound > 0 {
			slot.Rows = append(slot.Rows, []string{b, rl, "MATERIAL", fmtR(c.EnhanceHours), fmtR(c.MaterialBound)})
		}
		fs, err := Flows(in, c)
		if err != nil {
			return nil, nil, err
		}
		for _, f := range fs {
			flow.Rows = append(flow.Rows, []string{b, rl, f.Resource, fmt.Sprintf("%.0f", f.Minted), fmt.Sprintf("%.0f", f.Consumed), fmt.Sprintf("%.0f", f.Net), fmt.Sprintf("%.0f", f.MarketPay)})
		}
	}
	return []Section{cyc, enh, src, slot, flow}, review, nil
}

// sensitivityScenarios vary one assumption of the base at a time (23 §10).
func sensitivityScenarios() []GradScenario {
	var out []GradScenario
	add := func(name string, f func(*GradScenario)) {
		sc := BaseGradScenario()
		sc.Name = name
		f(&sc)
		out = append(out, sc)
	}
	for _, h := range GradDailyHours {
		add(fmt.Sprintf("daily_%sh", f64(float64(h)/1000)), func(s *GradScenario) { s.DailyMilliHours = h })
	}
	add("solo", func(s *GradScenario) { s.Party = PartySolo })
	for _, t := range GradTradeBPS {
		add("trade_"+pctText(t), func(s *GradScenario) { s.TradeBPS = t })
	}
	for _, a := range GradAutoShareBPS[1:] {
		add("auto_"+pctText(a), func(s *GradScenario) { s.AutoShareBPS = a })
	}
	add("class_skew", func(s *GradScenario) { s.ClassWeights = GradSkewWeights })
	return out
}

func subInput(in GraduationInput) GraduationInput {
	n := in.Characters
	if n <= 0 {
		n = DefaultGradCharacters
	}
	in.Characters = max(n/10, min(n, gradMinSensitivity))
	return in
}

func sensitivitySections(in GraduationInput, targets []GradTarget) ([]Section, error) {
	sub := subInput(in)
	cols := []string{"scenario"}
	for _, t := range targets {
		cols = append(cols, t.name()+" p50/p90")
	}
	sens := Section{Title: fmt.Sprintf("敏感性（每次只改一项假设，%d 名虚拟角色）", sub.Characters), Columns: cols}
	cls := Section{Title: "门派人口偏移（class_skew，各门派 P50 有效小时）", Columns: []string{"band", "realm", "class", "weight_bps", "p50"}}
	for _, sc := range sensitivityScenarios() {
		res, err := GraduationCycles(sub, sc, targets)
		if err != nil {
			return nil, err
		}
		row := []string{sc.Name}
		for _, c := range res {
			row = append(row, fmtH(c.Hours.P50)+" / "+fmtH(c.Hours.P90))
			if sc.Name != "class_skew" || c.Target.Band == build.BandG1 {
				continue
			}
			for i, id := range sub.Loot.Classes {
				cls.Rows = append(cls.Rows, []string{string(c.Target.Band), string(c.Target.Realm), string(id), i64(GradSkewWeights[min(i, len(GradSkewWeights)-1)]), fmtH(c.ClassP50[id])})
			}
		}
		sens.Rows = append(sens.Rows, row)
	}
	return []Section{sens, cls}, nil
}

func diffSection(rows []DiffRow) Section {
	s := Section{Title: "参数覆盖前后差异（BG-10，同一种子）", Columns: []string{"metric", "unit", "before", "after", "delta"}}
	for _, r := range rows {
		d := "—"
		if !math.IsInf(r.Before, 0) && !math.IsInf(r.After, 0) {
			d = fmt.Sprintf("%.2f", r.After-r.Before)
		}
		s.Rows = append(s.Rows, []string{r.Metric, r.Unit, fmtH(r.Before), fmtH(r.After), d})
	}
	return s
}
