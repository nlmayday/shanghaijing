package sim

import (
	"fmt"
	"sort"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// Extreme is shj-sim extreme (P1-D19, CBT-B03 of 07_qa/02 §4.3): for each
// manual, legal G3 builds at their output, survival, cooldown-and-mana and
// role extremes on three grade/aptitude ceilings, compared at the same
// node with the G1 ruler of make sim-combat's G3/G1 scan (PVE DPS and PVP
// EHP from the timeline kernel), judged against band_ratio_limit.
func Extreme(e *CombatEnv, o CombatOptions) (Report, error) {
	return extremeReport(e, o, e.manualOrder())
}

// extremeRow is one measured build.
type extremeRow struct {
	b          extremeBuild
	m          extremeMetrics
	dpsR, ehpR float64
	verdict    string
}

func extremeReport(e *CombatEnv, o CombatOptions, manuals []build.ManualID) (Report, error) {
	bs, err := e.extremeBuilds(o, manuals)
	if err != nil {
		return Report{}, err
	}
	legal, err := e.extremeLegality(bs)
	if err != nil {
		return Report{}, err
	}
	dpsL, ehpL := e.ratioLimit("PVE_DPS"), e.ratioLimit("PVP_EHP")
	base, err := parallel(o, 2*len(manuals), func(i int) ([2]float64, error) {
		band := dpsL.Den
		if i%2 == 1 {
			band = dpsL.Num
		}
		d, h, err := e.sustain(manuals[i/2], band, o)
		return [2]float64{d, h}, err
	})
	if err != nil {
		return Report{}, err
	}
	g1 := map[build.ManualID][2]float64{}
	ruler := map[build.ManualID][2]float64{}
	for i, m := range manuals {
		g1[m], ruler[m] = base[2*i], [2]float64{base[2*i+1][0] / base[2*i][0], base[2*i+1][1] / base[2*i][1]}
	}
	rows, err := parallel(o, len(bs), func(i int) (extremeRow, error) {
		m, err := e.measure(bs[i].Spec, o, max(o.Seeds, 1), true, true)
		if err != nil {
			return extremeRow{}, err
		}
		r := extremeRow{b: bs[i], m: m, dpsR: m.DPS / g1[bs[i].Spec.Manual][0], ehpR: m.EHP / g1[bs[i].Spec.Manual][1]}
		r.verdict = ratioVerdict(r.dpsR, r.ehpR, dpsL, ehpL)
		return r, nil
	})
	if err != nil {
		return Report{}, err
	}
	rep, err := e.extremeLayout(o, manuals, rows, g1, ruler, legal)
	if err != nil {
		return rep, err
	}
	sweep, err := e.extremeSweep(o, rows, g1)
	if err != nil {
		return rep, err
	}
	rep.Sections = append(rep.Sections[:2], append([]Section{sweep}, rep.Sections[2:]...)...)
	return rep, nil
}

// extremeSweep re-measures each manual's high_max output and survival
// builds (same layout and uniques) at every sweep aptitude, to show at
// which aptitude the ratios cross the limits. Every swept build is checked
// like the others.
func (e *CombatEnv) extremeSweep(o CombatOptions, rows []extremeRow, g1 map[build.ManualID][2]float64) (Section, error) {
	dpsL, ehpL := e.ratioLimit("PVE_DPS"), e.ratioLimit("PVP_EHP")
	s := Section{Title: "资质扫描（最高常规品阶、各件同一资质、标尺兽魂；沿用 high_max 的布局与唯一件）",
		Columns: []string{"manual", "kind", "layout", "uniques", "aptitude", "pve_dps_ratio", "pvp_ehp_ratio", "verdict", "replay_pve"}}
	var specs []extremeSpec
	for _, r := range rows {
		if r.b.Spec.Ceiling != ceilHighMax || (r.b.Spec.Kind != kindOutput && r.b.Spec.Kind != kindSurvival) {
			continue
		}
		for _, a := range e.sweepPoints() {
			sp := r.b.Spec
			sp.Ceiling = sweepCeiling(a)
			specs = append(specs, sp)
		}
	}
	out, err := parallel(o, len(specs), func(i int) ([]string, error) {
		sp := specs[i]
		lo, err := e.extremeLoadout(sp)
		if err != nil {
			return nil, err
		}
		if _, err := e.extremeLegality([]extremeBuild{{Spec: sp, Loadout: lo}}); err != nil {
			return nil, err
		}
		m, err := e.measure(sp, o, max(o.Seeds, 1), true, true)
		if err != nil {
			return nil, err
		}
		d, h := m.DPS/g1[sp.Manual][0], m.EHP/g1[sp.Manual][1]
		a, _ := sp.Ceiling.sweepApt()
		return []string{string(sp.Manual), string(sp.Kind), sp.Layout, uniquesStr(sp), i64(int64(a)), f4(d), f4(h), ratioVerdict(d, h, dpsL, ehpL), m.PVE}, nil
	})
	s.Rows = out
	return s, err
}

// ratioVerdict judges the two ratios like the G3/G1 scan.
func ratioVerdict(d, h float64, dpsL, ehpL bind.RatioLimit) string {
	switch {
	case d > dpsL.Block.Float64() || h > ehpL.Block.Float64():
		return "BLOCKING"
	case d > dpsL.Observe.Float64() || h > ehpL.Observe.Float64():
		return "OBSERVE"
	}
	return "PASS"
}

// extremeLegality checks every piece, soul and build; an illegal one is a
// generator bug and stops the report.
func (e *CombatEnv) extremeLegality(bs []extremeBuild) (Section, error) {
	s := Section{Title: "合法性核对（rules/item、rules/soul、build_band G3）", Columns: []string{"check", "checked", "illegal"}}
	var pieces, souls int
	for _, b := range bs {
		for _, p := range b.Loadout.Equipment {
			if err := e.checkPiece(b.Loadout.Class, p); err != nil {
				return s, fmt.Errorf("sim: %s %s: %w", b.Spec.Key(), p.Slot, err)
			}
			pieces++
		}
		for _, x := range b.Loadout.Souls {
			if err := e.checkSoul(x); err != nil {
				return s, fmt.Errorf("sim: %s soul %s: %w", b.Spec.Key(), x.SpeciesID, err)
			}
			souls++
		}
		if err := e.checkG3(b.Loadout); err != nil {
			return s, fmt.Errorf("sim: %s: %w", b.Spec.Key(), err)
		}
	}
	s.Rows = [][]string{{"equipment.piece", i64(int64(pieces)), "0"}, {"soul", i64(int64(souls)), "0"}, {"build.g3_structure", i64(int64(len(bs))), "0"}}
	return s, nil
}

func (e *CombatEnv) extremeLayout(o CombatOptions, manuals []build.ManualID, rows []extremeRow, g1, ruler map[build.ManualID][2]float64, legal Section) (Report, error) {
	dpsL, ehpL := e.ratioLimit("PVE_DPS"), e.ratioLimit("PVP_EHP")
	main := Section{Title: fmt.Sprintf("极端构筑 G3/G1（节点 %d，%s 极端构筑 / %s 标尺）", e.Ruler.Node, dpsL.Num, dpsL.Den),
		Columns: []string{"manual", "ceiling", "kind", "objective", "layout", "uniques", "pve_dps_g1", "pve_dps_ext", "pve_dps_ratio",
			"pvp_ehp_g1", "pvp_ehp_ext", "pvp_ehp_ratio", "verdict", "replay_pve", "replay_pvp"}}
	br := Section{Title: fmt.Sprintf("越过硬上限的构筑（PVE DPS %s、PVP EHP %s）", f4(dpsL.Block.Float64()), f4(ehpL.Block.Float64())),
		Columns: []string{"manual", "ceiling", "kind", "metric", "ratio", "limit", "loadout", "replay"}}
	panel := Section{Title: "面板与装配明细", Columns: []string{"build", "atk_rel", "hp_rel", "def_rel", "crit", "crit_mult", "pct_pen", "capped", "loadout"}}
	var review []string
	for _, r := range rows {
		s := r.b.Spec
		main.Rows = append(main.Rows, []string{string(s.Manual), string(s.Ceiling), string(s.Kind), string(e.objective(s.Manual, s.Kind)), s.Layout,
			uniquesStr(s), f1(g1[s.Manual][0]), f1(r.m.DPS), f4(r.dpsR), f1(g1[s.Manual][1]), f1(r.m.EHP), f4(r.ehpR), r.verdict, r.m.PVE, r.m.PVP})
		lo := loadoutStr(r.b.Loadout)
		for _, x := range []struct {
			metric       string
			ratio, limit float64
			replay       string
		}{{"PVE_DPS", r.dpsR, dpsL.Block.Float64(), r.m.PVE}, {"PVP_EHP", r.ehpR, ehpL.Block.Float64(), r.m.PVP}} {
			if x.ratio > x.limit {
				br.Rows = append(br.Rows, []string{string(s.Manual), string(s.Ceiling), string(s.Kind), x.metric, f4(x.ratio), f4(x.limit), lo, x.replay})
				review = append(review, fmt.Sprintf("%s %s %s：%s G3/G1 %s 越过硬上限 %s（重放 %s）", s.Manual, s.Ceiling, s.Kind, x.metric, f4(x.ratio), f4(x.limit), x.replay))
			}
		}
		prow, err := e.panelRow(s, lo)
		if err != nil {
			return Report{}, err
		}
		panel.Rows = append(panel.Rows, prow)
	}
	sum := extremeSummary(manuals, rows, ruler)
	r := Report{Command: "extreme", Notes: e.extremeNotes(o, len(rows)), Sections: []Section{sum, main, br, panel, legal}, Review: review}
	return r, nil
}

func extremeSummary(manuals []build.ManualID, rows []extremeRow, ruler map[build.ManualID][2]float64) Section {
	s := Section{Title: "各功法汇总", Columns: []string{"manual", "ruler_dps_ratio", "ruler_ehp_ratio", "max_dps_ratio", "max_dps_build",
		"max_ehp_ratio", "max_ehp_build", "blocking", "observe"}}
	for _, m := range manuals {
		var bd, bh extremeRow
		blocking, observe := 0, 0
		for _, r := range rows {
			if r.b.Spec.Manual != m {
				continue
			}
			if r.dpsR > bd.dpsR {
				bd = r
			}
			if r.ehpR > bh.ehpR {
				bh = r
			}
			switch r.verdict {
			case "BLOCKING":
				blocking++
			case "OBSERVE":
				observe++
			}
		}
		s.Rows = append(s.Rows, []string{string(m), f4(ruler[m][0]), f4(ruler[m][1]), f4(bd.dpsR), shortKey(bd.b.Spec), f4(bh.ehpR), shortKey(bh.b.Spec),
			i64(int64(blocking)), i64(int64(observe))})
	}
	return s
}

func shortKey(s extremeSpec) string { return string(s.Ceiling) + "/" + string(s.Kind) }

func uniquesStr(s extremeSpec) string {
	if len(s.Uniques) == 0 {
		return "-"
	}
	var u []string
	for _, x := range s.Uniques {
		u = append(u, string(x.Slot)+"="+string(x.Unique))
	}
	return strings.Join(u, ",")
}

// loadoutStr is a build's full assembly: every piece (slot, template,
// grade, aptitude, enhance, set or unique, affixes with tier and value)
// and every soul (species, grade, aptitude, passive, natal or wild).
func loadoutStr(lo build.Loadout) string {
	var parts []string
	for _, p := range lo.Equipment {
		tag := "loose"
		if p.SetID != "" {
			tag = string(p.SetID)
		}
		if p.UniqueID != "" {
			tag = string(p.UniqueID)
		}
		var af []string
		for _, a := range p.Affixes {
			af = append(af, fmt.Sprintf("%s T%d=%d", a.AffixID, a.Tier, a.Value))
		}
		parts = append(parts, fmt.Sprintf("%s:%s/%s/R%d/+%d/%s/share%d[%s]", p.Slot, p.TemplateID, p.Grade, p.Aptitude, p.EnhanceLevel, tag, p.BaseShare, strings.Join(af, ",")))
	}
	for _, s := range lo.Souls {
		parts = append(parts, fmt.Sprintf("soul:%s/%s/R%d/%s/%s", s.SpeciesID, s.Grade, s.Aptitude, s.PassiveAffix, s.SourceCategory))
	}
	return strings.Join(parts, "; ")
}

// panelRow is the build's combat panel relative to the node anchors, and
// the stats the 05 §10 caps cut (overflow > 0).
func (e *CombatEnv) panelRow(s extremeSpec, lo string) ([]string, error) {
	c, err := e.extremeFighter(s, "a", 0)
	if err != nil {
		return nil, err
	}
	a, err := e.anchors()
	if err != nil {
		return nil, err
	}
	st := c.Panel.Stats
	rel := func(id attr.StatID, anchor int64) string { return f4(float64(st[id].Effective) / float64(anchor)) }
	var capped []string
	for id, v := range st {
		if v.Overflow > 0 {
			capped = append(capped, string(id))
		}
	}
	sort.Strings(capped)
	cs := strings.Join(capped, ",")
	if cs == "" {
		cs = "-"
	}
	atk := f4(float64(st[attr.StatAtkMin].Effective+st[attr.StatAtkMax].Effective) / 2 / float64(a.Attack))
	return []string{s.Key(), atk, rel(attr.StatHPMax, a.HP), rel(attr.StatDef, a.Defense),
		i64(st[attr.StatCritChance].Effective), i64(st[attr.StatCritMult].Effective), i64(st[attr.StatPercentPen].Effective), cs, lo}, nil
}

func (e *CombatEnv) extremeNotes(o CombatOptions, n int) []string {
	grades := []string{}
	for _, c := range extremeCeilings {
		g, _ := e.ceilingGrade(c)
		grades = append(grades, fmt.Sprintf("%s=%s", c, g))
	}
	notes := []string{
		coverage(fmt.Sprintf("%d 个构筑（功法 × %d 档上限 × %d 种极端）", n, len(extremeCeilings), len(extremeKinds)), fmt.Sprintf("节点 %d", e.Ruler.Node),
			fmt.Sprintf("每个构筑 PVE %d 个种子取平均、PVP 1 局取 EHP；选型每候选 %d 个种子", max(o.Seeds, 1), min(max(o.Seeds, 1), extremeSelectSeeds))),
		"上限档：" + strings.Join(grades, "、") + "；high_floor 关键四槽散件资质取 build_band 下限、其余 1.00，另两档取天然资质上限；强化取最高级",
		"极端：OUTPUT 攻击/穿透/暴击/暴伤/增伤/攻速，SURVIVAL 生命/防御/减伤/护盾/抗暴/韧性/吸血，TEMPO 冷却/灵力恢复/灵力上限/攻速，ROLE 按 build_recommendation.affix_priority；各自之后补该功法该部位的合格词条",
		"选型：套装布局（标尺布局、职业六件、职业套＋通用套 2–4 件）与散件槽唯一件，按目标指标（OUTPUT/TEMPO 取 PVE DPS，SURVIVAL 取 PVP EHP，ROLE 取 role_weight_profile 权重最大项）逐步取最大",
		"同节点比较：G1 用 make sim-combat 的 G3/G1 扫描同一组 sustain 运行；G3 极端构筑经 matrix.Assemble 装配，PVE 打不死的单体对手，PVP 对手为 G3 标尺",
		"未覆盖：词条条数只取该品阶可掷出的最大值（超预算由 item.FitBudget 按规则处理），未枚举少词条以保基础份额的变体",
		"未覆盖：兽魂物种固定为 23§5 的组合（build_recommendation.soul_plan），不枚举其他物种；不带变异（变异为随机触发效果，未做选型）",
		"未覆盖：词条库没有冷却缩减词条，TEMPO 只能取灵力与攻速；唯一件只在套装布局空出的槽位上试",
		"未覆盖：标尺字段缺口 ISS-121、ISS-124 已由 DEC-2026-092、096 裁决并录入，本扫描无因字段缺失而跳过的项",
	}
	return append(notes, e.gapNotes()...)
}
