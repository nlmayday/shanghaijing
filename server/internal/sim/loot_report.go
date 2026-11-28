package sim

import (
	"fmt"
	"math"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/loot"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/soul"
)

var estimateColumns = []string{"stratum", "metric", "trials", "hits", "observed", "theory", "ci_low", "ci_high", "within"}

// Loot is shj-sim loot (P0-D12; P0-G06): regular pools by monster tier,
// realm, scene and luck with observed and theoretical rates and their
// Bonferroni simultaneous 99% intervals (DEC-2026-088); tail pools sampled to 1000 expected hits; generation legality;
// source reachability; the 150-kill table and the fragment supply model.
func Loot(in LootInput) (Report, error) {
	in = in.withDefaults()
	b := in.Bundle
	r := Report{Command: "loot"}
	p := b.Loot.Params
	strata := Strata(p)
	res, err := runStrata(p, strata, in)
	if err != nil {
		return r, err
	}
	regChecks, tailWanted, err := regularChecks(p, res)
	if err != nil {
		return r, err
	}
	tailChecks := tailChecks(p, res, tailWanted, in)
	m := int64(len(regChecks) + len(tailChecks))
	z := BonferroniZ(FamilyAlpha, m)
	regular := Section{Title: regularTitle, Columns: estimateColumns, Rows: judgeRows(regChecks, z)}
	tail := Section{Title: "尾部池：品阶抽取", Columns: estimateColumns, Rows: judgeRows(tailChecks, z)}
	hand, err := Hand150(p, b.Econ.Params)
	if err != nil {
		return r, err
	}
	legal, err := legalitySection(b.Item.Params, b.Soul.Params, p, res, in)
	if err != nil {
		return r, err
	}
	reach, err := reachSection(p)
	if err != nil {
		return r, err
	}
	fin, err := NewFragmentInput(b, in.Source)
	if err != nil {
		return r, err
	}
	frag, err := fragmentSections(fin)
	if err != nil {
		return r, err
	}
	r.Notes = []string{
		fmt.Sprintf("常规池每层 %d 次死亡（固定种子，第 i 次死亡事件 ID 为层种子 + i）；比率按命中次数判定是否落在理论值的区间（n·p ± z·√(n·p·(1−p)) + ½），不比较四舍五入后的百分比。", in.Samples),
		fmt.Sprintf("区间口径（DEC-2026-088）：Bonferroni 同时 %s 置信区间。常规池与尾部池共 %d 项检验，族错误率 α = %g 按项数均分，每项按 α/%d 双侧判定，z = Φ⁻¹(1 − α/(2·%d)) = %.4f（未校正的单项 99%% z 为 %.4f）；灵石均值按同一 z 判定。全部项落在区间内才算通过。", ConfidenceCI, m, FamilyAlpha, m, m, z, Z99),
		FragmentNote(fin),
		fmt.Sprintf("常规池里期望命中不足 %d 的品阶移到尾部池：按同一 RNG_GEN 步骤直接抽取该层品阶池，样本数放大到期望命中不少于 %d。", MinTailHits, MinTailHits),
	}
	summary := ciSummary(z, regular, tail)
	r.Sections = append([]Section{summary, regular, tail, hand, legal, reach}, frag...)
	misses := append(failures(regular, "常规池"), failures(tail, "尾部池")...)
	if len(misses) > 0 {
		r.Review = append(r.Review, fmt.Sprintf("以下 %d 项落在 Bonferroni 同时 99%% 区间外（z = %.4f），须核对理论值或抽样：", len(misses), z))
	}
	r.Review = append(r.Review, misses...)
	r.Review = append(r.Review, fragmentReview(frag[0])...)
	r.Review = append(r.Review, legalityFailures(legal)...)
	r.Review = append(r.Review, reachFailures(reach)...)
	return r, nil
}

// Interval conventions of the loot report (07_qa/02 §6; DEC-2026-088):
// all metrics share one family error rate, split evenly (Bonferroni).
const (
	FamilyAlpha  = 0.01
	ciAllInside  = "全部落在同时 99% 区间内"
	regularTitle = "常规池：实测值、理论值与同时 99% 置信区间（Bonferroni）"
)

// ciSummary counts the judged metrics and those outside their
// simultaneous interval; the report passes only with none outside.
func ciSummary(z float64, secs ...Section) Section {
	var m, k int64
	for _, s := range secs {
		for _, r := range s.Rows {
			m++
			if r[len(r)-1] == "false" {
				k++
			}
		}
	}
	verdict := ciAllInside
	if k > 0 {
		verdict = "有项落在区间外"
	}
	return Section{Title: "区间判定汇总", Columns: []string{"metrics", "family_alpha", "per_test_alpha", "z", "outside", "verdict"},
		Rows: [][]string{{i64(m), f64(FamilyAlpha), f64(FamilyAlpha / float64(max(m, 1))), f64(z), i64(k), verdict}}}
}

// lootCheck is one judged metric; its row depends on the interval's z,
// which is known once every metric is counted.
type lootCheck func(z float64) []string

func binCheck(stratum, metric string, trials, hits int64, p float64) lootCheck {
	return func(z float64) []string { return estimateRow(stratum, metric, BinomialCIZ(trials, hits, p, z)) }
}

func judgeRows(cs []lootCheck, z float64) [][]string {
	rows := make([][]string, 0, len(cs))
	for _, c := range cs {
		rows = append(rows, c(z))
	}
	return rows
}

// tailWant is one grade moved from the regular table to the tail table.
type tailWant struct {
	stratum int
	soul    bool
	grade   int
	p       float64
}

func regularChecks(p loot.Params, res []stratumResult) ([]lootCheck, []tailWant, error) {
	var s []lootCheck
	var tails []tailWant
	for i, x := range res {
		tp, _ := tierProfile(p, x.s.Ev.Tier)
		name := x.s.Name
		add := func(metric string, n, k int64, pr float64) { s = append(s, binCheck(name, metric, n, k, pr)) }
		add("equip.success", x.t.equipRolls, x.t.equipHits, tp.EquipChance.Float64())
		if x.t.soulRolls > 0 {
			add("soul.success", x.t.soulRolls, x.t.soulHits, tp.SoulChance.Float64())
		}
		add("material.success", x.t.matRolls, x.t.matHits, tp.MaterialChance.Float64())
		for gi, g := range p.Grades {
			pe := share(x.equipDist.Weights, gi)
			if pe > 0 && float64(x.t.equipment)*pe < MinTailHits {
				tails = append(tails, tailWant{stratum: i, grade: gi, p: pe})
			} else if pe > 0 || x.t.equipGrades[gi] > 0 {
				add("equip.grade."+string(g), x.t.equipment, x.t.equipGrades[gi], pe)
			}
			ps := share(x.soulDist, gi)
			if x.t.soulRolls == 0 {
				continue
			}
			if ps > 0 && float64(x.t.souls)*ps < MinTailHits {
				tails = append(tails, tailWant{stratum: i, soul: true, grade: gi, p: ps})
			} else if ps > 0 || x.t.soulGrades[gi] > 0 {
				add("soul.grade."+string(g), x.t.souls, x.t.soulGrades[gi], ps)
			}
		}
		exp, err := loot.ExpectedYield(p, x.s.Ev.Tier, x.s.Ev.Node, 1)
		if err != nil {
			return s, nil, err
		}
		stone, theory := x.t.stone, exp.SpiritStone
		s = append(s, func(z float64) []string {
			m := stone.JudgeZ(theory, z)
			return []string{name, "spirit_stone.mean", i64(m.N), "", f64(m.Observed), f64(m.Theory), f64(m.Low), f64(m.High), strconv.FormatBool(m.Within)}
		})
	}
	return s, tails, nil
}

func estimateRow(stratum, metric string, e Estimate) []string {
	return []string{stratum, metric, i64(e.Trials), i64(e.Hits), f64(e.Observed), f64(e.Theory), f64(e.Low), f64(e.High), strconv.FormatBool(e.Within)}
}

// tailChecks samples the grade draw of each tail grade directly on the
// RNG_GEN grade step, enough draws for MinTailHits expected hits.
func tailChecks(p loot.Params, res []stratumResult, wants []tailWant, in LootInput) []lootCheck {
	var s []lootCheck
	streams := contract.PlatformStreams{}
	for k, w := range wants {
		x := res[w.stratum]
		weights, step, kind := x.equipDist.Weights, item.GenStepGrade, "equip"
		if w.soul {
			weights, step, kind = x.soulDist, soul.GenStepGrade, "soul"
		}
		n := TailSamples(in.Samples, w.p)
		base := (in.Seed+1)*stratumSeedStride*1000 + uint64(k+1)*stratumSeedStride
		var hits int64
		for i := range n {
			gi, err := streams.Gen(base+uint64(i), step).WeightedPick(weights)
			if err == nil && gi == w.grade {
				hits++
			}
		}
		s = append(s, binCheck(x.s.Name, fmt.Sprintf("%s.grade.%s (期望命中 %.0f)", kind, p.Grades[w.grade], float64(n)*w.p), n, hits, w.p))
	}
	return s
}

func failures(s Section, what string) []string {
	var out []string
	for _, r := range s.Rows {
		if r[len(r)-1] == "false" {
			out = append(out, fmt.Sprintf("%s %s %s：实测 %s 不在理论值 %s 的同时 99%% 区间 [%s, %s]", what, r[0], r[1], r[4], r[5], r[6], r[7]))
		}
	}
	return out
}

// Hand150 is the 150-kill table of master §11: the expectation of one
// effective hour of normal kills at the first node of every realm, against
// the normal spirit-stone source cap (600r).
func Hand150(p loot.Params, ep econ.Params) (Section, error) {
	s := Section{Title: "150 杀手算（普通怪，每有效小时）", Columns: []string{"node", "realm", "kills", "cultivation", "equipment", "material", "spirit_stone", "cap_600r", "within_600r"}}
	if len(p.Tiers) == 0 {
		return s, fmt.Errorf("sim: no loot tiers")
	}
	normal := p.Tiers[0].Tier
	kills := ep.Trade.Baseline.KillsPerHour
	var capR int64
	for _, src := range ep.StoneSources {
		if src.ID == string(normal) {
			capR = src.CapR
		}
	}
	for _, rp := range p.Realms {
		e, err := loot.ExpectedYield(p, normal, rp.NodeMin, kills)
		if err != nil {
			return s, err
		}
		capMilli, err := rp.Radicand.Scale(capR*1000, num.Floor)
		if err != nil {
			return s, err
		}
		cap := float64(capMilli) / 1000
		s.Rows = append(s.Rows, []string{i64(int64(rp.NodeMin)), string(rp.Realm), i64(kills), f64(e.Cultivation), f64(e.Equipment), f64(e.Material),
			f64(math.Round(e.SpiritStone*1e6) / 1e6), f64(cap), strconv.FormatBool(e.SpiritStone <= cap+1e-9)})
	}
	return s, nil
}

// DeathOutcome is a death and the instances its requests generate.
type DeathOutcome struct {
	Death     loot.DeathResult
	Equipment []build.EquipmentInstance
	Souls     []build.SoulInstance
}

// ResolveWithInstances resolves a death and generates every equipment and
// soul request with the same streams (TC-RNG-001: loot and generation draw
// on RNG_LOOT and RNG_GEN only, so combat draws never change them).
func ResolveWithInstances(b bind.Bundle, ev loot.DeathEvent, s contract.Streams) (DeathOutcome, error) {
	d, err := loot.ResolveDeath(b.Loot.Params, ev, s)
	if err != nil {
		return DeathOutcome{}, err
	}
	out := DeathOutcome{Death: d}
	for _, req := range d.Equipment {
		if req.AptitudeScheme == "" {
			req.AptitudeScheme = bind.SchemeNatural
		}
		g, err := item.Generate(b.Item.Params, req, s)
		if err != nil {
			return out, err
		}
		out.Equipment = append(out.Equipment, g.Instance)
	}
	for _, req := range d.Souls {
		g, err := soul.Generate(b.Soul.Params, wildSoul(req), s)
		if err != nil {
			return out, err
		}
		out.Souls = append(out.Souls, g.Instance)
	}
	return out, nil
}

// wildSoul marks a natural drop request as a wild soul (08 §2): loot leaves
// the category to the caller, as it leaves the aptitude scheme.
func wildSoul(req soul.GenerateRequest) soul.GenerateRequest {
	if req.Category == "" {
		req.Category = soul.CategoryWild
	}
	return req
}
