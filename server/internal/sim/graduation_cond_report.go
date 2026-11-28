package sim

import (
	"fmt"
	"math"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/loot"
)

// condBands are the two bands the analysis covers.
var condBands = []build.Band{build.BandG2, build.BandG3}

// CondTradeBPS are the trade participation rows of the analysis.
var CondTradeBPS = []int64{0, 4000, 8000, 10000}

// condLineChars is the population of one map line (task: 30 per line).
const condLineChars = 30

// GraduationConds is shj-sim graduation-conds: condition decomposition,
// trade rows, hourly supply and the three directions' scans for G2/G3.
func GraduationConds(ci CondInput) (Report, error) {
	r := Report{Command: "graduation-conds", Notes: condNotes(ci)}
	steps := []func(CondInput) ([]Section, error){condDecompSections, condTradeSections, condSupplySections, condDirectionSections}
	for _, f := range steps {
		secs, err := f(ci)
		if err != nil {
			return r, err
		}
		r.Sections = append(r.Sections, secs...)
	}
	return r, nil
}

func condNotes(ci CondInput) []string {
	n := ci.Grad.Characters
	if n <= 0 {
		n = DefaultGradCharacters
	}
	return []string{
		fmt.Sprintf("分析工具，不改任何规则与配置。%d 名虚拟角色，基准场景（每日 2 小时、固定队、交易 40%%、全手动、精英 1 只/小时）。", n),
		"每件掉落另抽资质（07§5 区间内均匀）与合格词条（07§7.3 条数分布，按部位合法家族数无放回抽，忽略互斥；功法取各门派第一条，八条功法的合格词条均为正式行）。等效散件（同部位宝品及以上非套装件，资质不低于 1.00×(1−套装预留)）可顶替套装成员，计入的件中真套装件不少于 build_band.min_true_set_pieces（G2 1 件、G3 4 件，DEC-2026-097）；资质下限只判非套装部位，G2 不设、G3 只判关键四槽 1.20（DEC-2026-093、095）。",
		"兽魂：自掉与市场的天然魂（10§9、§10.2），同物种 3 合 1 凡→灵→宝不计成本（08§12），本命在金丹起为宝品且可在三物种中重选；团队首领实例版不掉魂；功能闭环不判。",
		"强化按 F_G 取固定小时；各条件组合的小时数为同一角色各条件达成时刻的较晚者（共同随机数，组合单调）。",
	}
}

func condPct(v float64) string {
	if math.IsInf(v, 1) {
		return "> 上限"
	}
	return fmt.Sprintf("%.1f", v)
}

// condOrder lists singles, pairs, all but one and the full set.
func condOrder() []CondMask {
	var singles, pairs, butOne []CondMask
	for a := CondSet; a <= CondSoul; a <<= 1 {
		singles = append(singles, a)
		butOne = append(butOne, (condMasks-1)&^a)
		for b := a << 1; b <= CondSoul; b <<= 1 {
			pairs = append(pairs, a|b)
		}
	}
	return append(append(append(singles, pairs...), butOne...), condMasks-1)
}

func condDecompSections(ci CondInput) ([]Section, error) {
	var out []Section
	for _, b := range condBands {
		base, err := CondCycles(ci, BaseGradScenario(), b)
		if err != nil {
			return nil, err
		}
		rf := ci
		rf.Reforge = true
		ref, err := CondCycles(rf, BaseGradScenario(), b)
		if err != nil {
			return nil, err
		}
		s := Section{Title: fmt.Sprintf("%s 条件拆解（有效小时，上限 %.0f）", b, base.CapHours),
			Columns: []string{"conditions", "p50", "p90", "reached", "p50_ideal_reforge", "p90_ideal_reforge"}}
		for _, m := range condOrder() {
			x, y := base.Rows[m], ref.Rows[m]
			s.Rows = append(s.Rows, []string{m.String(), condPct(x.Hours.P50), condPct(x.Hours.P90), fmt.Sprintf("%.4f", x.Reached),
				condPct(y.Hours.P50), condPct(y.Hours.P90)})
		}
		out = append(out, s)
	}
	return out, nil
}

func condTradeSections(ci CondInput) ([]Section, error) {
	s := Section{Title: "交易参与率（P50 有效小时）：graduation（与六条件同一判定，DEC-2026-099）、只判套装、全部六条件",
		Columns: []string{"band", "trade", "graduation_p50", "set_only_p50", "all_p50", "all_reached"}}
	for _, b := range condBands {
		bd, err := ci.Grad.band(b)
		if err != nil {
			return nil, err
		}
		for _, t := range CondTradeBPS {
			sc := BaseGradScenario()
			sc.TradeBPS = t
			d14, err := GraduationCycles(ci.Grad, sc, []GradTarget{{Band: b, Realm: bd.JudgeRealm, Kind: TargetFull}})
			if err != nil {
				return nil, err
			}
			cr, err := CondCycles(ci, sc, b)
			if err != nil {
				return nil, err
			}
			all := cr.Rows[condMasks-1]
			s.Rows = append(s.Rows, []string{string(b), fmt.Sprintf("%d%%", t/100), condPct(d14[0].Hours.P50),
				condPct(cr.Rows[CondSet].Hours.P50), condPct(all.Hours.P50), fmt.Sprintf("%.4f", all.Reached)})
		}
	}
	return []Section{s}, nil
}

// condSupply is one source kind's hourly equipment numbers for a band.
type condSupply struct {
	draws, bao, set, uni float64
	usable               []float64 // usable set pieces per class
}

func condSupplySections(ci CondInput) ([]Section, error) {
	s := Section{Title: fmt.Sprintf("每小时产出（每角色，交易 0%%；全服按每分线 %d 人）", condLineChars),
		Columns: []string{"band", "source", "equip_per_h", "bao_plus_per_h", "set_per_h", "usable_set_per_h_by_class", "set_per_h_per_line"}}
	for _, b := range condBands {
		sc := BaseGradScenario()
		sc.TradeBPS = 0
		cw, err := newCondWorldBand(ci, sc, b)
		if err != nil {
			return nil, err
		}
		sup := cw.supply()
		var tot condSupply
		tot.usable = make([]float64, len(cw.p.Classes))
		for k := range nSrc {
			x, ok := sup[k]
			if !ok {
				continue
			}
			tot.draws, tot.bao, tot.set = tot.draws+x.draws, tot.bao+x.bao, tot.set+x.set
			for c := range x.usable {
				tot.usable[c] += x.usable[c]
			}
			s.Rows = append(s.Rows, cw.supplyRow(b, srcNames[k], x))
		}
		s.Rows = append(s.Rows, cw.supplyRow(b, "total", tot))
	}
	return []Section{s}, nil
}

func (cw *condWorld) supplyRow(b build.Band, name string, x condSupply) []string {
	u := ""
	for c, v := range x.usable {
		if c > 0 {
			u += " / "
		}
		u += fmt.Sprintf("%s %.4f", cw.p.Classes[c], v)
	}
	return []string{string(b), name, fmt.Sprintf("%.4f", x.draws), fmt.Sprintf("%.4f", x.bao), fmt.Sprintf("%.5f", x.set), u,
		fmt.Sprintf("%.3f", x.set*condLineChars)}
}

// supply sums the kept outcome tables by source kind; team bosses at the
// weekly cap spread over the week's effective hours.
func (cw *condWorld) supply() map[srcKind]condSupply {
	out := map[srcKind]condSupply{}
	add := func(k srcKind, rate float64, tab outcomeTable) {
		x := out[k]
		if x.usable == nil {
			x.usable = make([]float64, len(cw.p.Classes))
		}
		prev := 0.0
		for i, o := range tab.out {
			p := (tab.cum[i] - prev) / tab.rel * rate
			prev = tab.cum[i]
			x.draws += p
			if o.grade >= cw.baoIdx {
				x.bao += p
			}
			if o.unique >= 0 {
				x.uni += p
			}
			if o.set >= 0 {
				x.set += p
				for c := range cw.p.Classes {
					if cw.usableSet[c][o.set] && (o.slot != cw.weapon || int(o.class) == c) {
						x.usable[c] += p
					}
				}
			}
		}
		out[k] = x
	}
	for _, s := range cw.own {
		add(s.kind, s.rate, s.tab)
	}
	if cw.raidWeek > 0 {
		for _, r := range cw.raids {
			rate := float64(cw.raidWeek) / cw.weekHours / float64(len(cw.raids)) * float64(r.rolls) * r.draw * r.tab.rel
			add(srcRaid, rate, r.tab)
		}
	}
	return out
}

// condVariant is one direction's change, applied to a copy of the input.
type condVariant struct {
	name  string
	apply func(*CondInput, *GradScenario, build.Band)
}

func condDirectionSections(ci CondInput) ([]Section, error) {
	s := Section{Title: "三个方向的扫描（P50/P90 有效小时；existing = DEC-2026-099 前 D14 判定的条件（套装、品阶、强化），all = 六条件）",
		Columns: []string{"band", "direction", "variant", "existing_p50", "existing_p90", "all_p50", "all_p90", "all_reached"}}
	for _, b := range condBands {
		for _, v := range condVariants(b) {
			c, sc := ci, BaseGradScenario()
			c.Grad.Cond.Bands = cloneBands(ci.Grad.Cond.Bands)
			c.Grad.Bands = slices.Clone(ci.Grad.Bands)
			c.Grad.Loot.SetSources = slices.Clone(ci.Grad.Loot.SetSources)
			v.apply(&c, &sc, b)
			cr, err := CondCycles(c, sc, b)
			if err != nil {
				return nil, err
			}
			ex, all := cr.Rows[condExisting(c, b)], cr.Rows[condMasks-1]
			s.Rows = append(s.Rows, []string{string(b), v.name[:1], v.name[2:], condPct(ex.Hours.P50), condPct(ex.Hours.P90),
				condPct(all.Hours.P50), condPct(all.Hours.P90), fmt.Sprintf("%.4f", all.Reached)})
		}
	}
	return []Section{s}, nil
}

// condExisting is the conditions the D14 graduation run judged before
// DEC-2026-099 (set, grade, enhancement), kept as a reference column.
func condExisting(ci CondInput, b build.Band) CondMask {
	m := CondSet | CondEnhance
	if bd, err := ci.Grad.band(b); err == nil && bd.MinGradeCount > 0 {
		m |= CondGrade
	}
	return m
}

func cloneBands(m map[build.Band]condBand) map[build.Band]condBand {
	out := make(map[build.Band]condBand, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func setBand(c *CondInput, b build.Band, f func(*condBand)) {
	x := c.Grad.Cond.Bands[b]
	f(&x)
	c.Grad.Cond.Bands[b] = x
}

func setMinGrade(c *CondInput, b build.Band, n int) {
	for i := range c.Grad.Bands {
		if c.Grad.Bands[i].Band == b {
			c.Grad.Bands[i].MinGradeCount = n
		}
	}
}

// allSetSources lists every set at every elite-or-above monster of the
// band's realm (cave bosses included; 00 §6 region pools widened).
func allSetSources(c *CondInput, b build.Band) {
	bd, err := c.Grad.band(b)
	if err != nil {
		return
	}
	rr, err := econRealm(c.Grad.Econ, bd.JudgeRealm)
	if err != nil {
		return
	}
	var ids []build.SetID
	for _, s := range c.Grad.Loot.Sets {
		ids = append(ids, s.ID)
	}
	for _, t := range []loot.Tier{"ELITE", "CAVE_BOSS", "REGION_BOSS", "RAID_BOSS"} {
		for _, m := range monstersIn(c.Grad.Loot, t, rr) {
			c.Grad.Loot.SetSources = append(c.Grad.Loot.SetSources, loot.SetSource{Source: m.ID, Sets: ids})
		}
	}
}

func condVariants(b build.Band) []condVariant {
	base := int64(1000)
	v := []condVariant{{"-:base", func(*CondInput, *GradScenario, build.Band) {}}}
	for _, m := range []int64{2, 3, 5, 10} {
		v = append(v, condVariant{fmt.Sprintf("a:set_chance_%dbps", base*m), func(_ *CondInput, sc *GradScenario, _ build.Band) { sc.SetChanceBPS = base * m }})
	}
	v = append(v, condVariant{"a:all_sets_all_elite_plus_sources", func(c *CondInput, _ *GradScenario, b build.Band) { allSetSources(c, b) }})
	for _, m := range []int64{3, 5, 10} {
		v = append(v, condVariant{fmt.Sprintf("a:all_sources+set_chance_%dbps", base*m), func(c *CondInput, sc *GradScenario, b build.Band) {
			allSetSources(c, b)
			sc.SetChanceBPS = base * m
		}})
	}
	for _, e := range []int64{2000, 4000} {
		v = append(v, condVariant{fmt.Sprintf("a:elite_per_hour_%d", e/1000), func(_ *CondInput, sc *GradScenario, _ build.Band) { sc.ElitePerKiloHour = e }})
	}
	return append(v, relaxVariants(b)...)
}

func relaxVariants(b build.Band) []condVariant {
	var v []condVariant
	if b == build.BandG2 {
		for _, a := range []int64{10500, 0} {
			v = append(v, condVariant{fmt.Sprintf("b:key_apt_%d", a), func(c *CondInput, _ *GradScenario, b build.Band) { setBand(c, b, func(x *condBand) { x.KeyApt = a }) }})
		}
		for _, n := range []int{4, 3} {
			v = append(v, condVariant{fmt.Sprintf("b:bao_slots_%d", n), func(c *CondInput, _ *GradScenario, b build.Band) { setMinGrade(c, b, n) }})
		}
	} else {
		for _, a := range [][2]int64{{11500, 11200}, {11200, 10500}, {11200, 0}, {0, 0}} {
			v = append(v, condVariant{fmt.Sprintf("b:apt_key_%d_other_%d", a[0], a[1]), func(c *CondInput, _ *GradScenario, b build.Band) {
				setBand(c, b, func(x *condBand) { x.KeyApt, x.OtherApt = a[0], a[1] })
			}})
		}
		v = append(v, condVariant{"b:set_rule_four", func(c *CondInput, _ *GradScenario, b build.Band) { setRuleFour(c, b) }})
	}
	for _, d := range []int{2, 4, 6} {
		v = append(v, condVariant{fmt.Sprintf("b:affix_minus_%d", d), func(c *CondInput, _ *GradScenario, b build.Band) {
			setBand(c, b, func(x *condBand) { x.Affixes -= d })
		}})
	}
	return append(v, mixedVariants(b)...)
}

// mixedVariants combine directions (a) and (b); "m" in the table.
func mixedVariants(b build.Band) []condVariant {
	apt := func(key, other int64) func(*CondInput, build.Band) {
		return func(c *CondInput, b build.Band) {
			setBand(c, b, func(x *condBand) { x.KeyApt, x.OtherApt = key, other })
		}
	}
	src := func(bps int64) func(*CondInput, *GradScenario, build.Band) {
		return func(c *CondInput, sc *GradScenario, b build.Band) { allSetSources(c, b); sc.SetChanceBPS = bps }
	}
	if b == build.BandG2 {
		noSet := func(c *CondInput, b build.Band) { setRule(c, b, bind.SetRuleNone) }
		return []condVariant{
			{"b:no_set_equivalent", func(c *CondInput, _ *GradScenario, b build.Band) { noSet(c, b) }},
			{"b:no_set+key_apt_10500", func(c *CondInput, _ *GradScenario, b build.Band) { noSet(c, b); apt(10500, 0)(c, b) }},
			{"b:no_set+key_apt_0", func(c *CondInput, _ *GradScenario, b build.Band) { noSet(c, b); apt(0, 0)(c, b) }},
			{"a:all_sources+set_chance_10000bps+elite_per_hour_4", func(c *CondInput, sc *GradScenario, b build.Band) {
				src(10000)(c, sc, b)
				sc.ElitePerKiloHour = 4000
			}},
			{"m:all_sources+set_chance_10000bps+key_apt_0", func(c *CondInput, sc *GradScenario, b build.Band) { src(10000)(c, sc, b); apt(0, 0)(c, b) }},
		}
	}
	var v []condVariant
	for _, a := range [][2]int64{{12000, 0}, {11200, 0}} {
		v = append(v, condVariant{fmt.Sprintf("b:no_set+apt_key_%d_other_%d", a[0], a[1]),
			func(c *CondInput, _ *GradScenario, b build.Band) {
				setRule(c, b, bind.SetRuleNone)
				apt(a[0], a[1])(c, b)
			}})
	}
	for _, bps := range []int64{3000, 5000} {
		for _, a := range [][2]int64{{11200, 0}, {0, 0}} {
			v = append(v, condVariant{fmt.Sprintf("m:all_sources+set_chance_%dbps+apt_key_%d_other_%d", bps, a[0], a[1]),
				func(c *CondInput, sc *GradScenario, b build.Band) { src(bps)(c, sc, b); apt(a[0], a[1])(c, b) }})
		}
	}
	return v
}

func setRuleFour(c *CondInput, b build.Band) { setRule(c, b, bind.SetRuleFour) }

func setRule(c *CondInput, b build.Band, r bind.SetRule) {
	for i := range c.Grad.Bands {
		if c.Grad.Bands[i].Band == b {
			c.Grad.Bands[i].SetRule = r
		}
	}
}
