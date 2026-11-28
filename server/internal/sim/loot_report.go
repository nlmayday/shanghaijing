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
// realm, scene and luck with observed and theoretical rates and their 99%
// intervals; tail pools sampled to 1000 expected hits; generation legality;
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
	regular, tailWanted, err := regularSection(p, res)
	if err != nil {
		return r, err
	}
	tail := tailSection(p, res, tailWanted, in)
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
	frag, err := fragmentSection(DefaultFragmentInput(b))
	if err != nil {
		return r, err
	}
	r.Notes = []string{
		fmt.Sprintf("常规池每层 %d 次死亡（固定种子，第 i 次死亡事件 ID 为层种子 + i）；比率按命中次数判定是否落在理论值的 %s 区间（n·p ± z·√(n·p·(1−p)) + ½，z = %.4f），不比较四舍五入后的百分比。", in.Samples, ConfidenceCI, Z99),
		FragmentNote(),
		fmt.Sprintf("常规池里期望命中不足 %d 的品阶移到尾部池：按同一 RNG_GEN 步骤直接抽取该层品阶池，样本数放大到期望命中不少于 %d。", MinTailHits, MinTailHits),
	}
	summary := ciSummary(regular, tail)
	r.Sections = []Section{summary, regular, tail, hand, legal, reach, frag}
	misses := append(failures(regular, "常规池"), failures(tail, "尾部池")...)
	if summary.Rows[0][len(summary.Rows[0])-1] != ciConsistent {
		r.Review = append(r.Review, "区间外的项数超过抽样波动可解释的上界：")
	} else if len(misses) > 0 {
		r.Review = append(r.Review, fmt.Sprintf("以下 %d 项落在 99%% 区间外；项数在抽样波动可解释的范围内（见“区间判定汇总”），列出供核对：", len(misses)))
	}
	r.Review = append(r.Review, misses...)
	r.Review = append(r.Review, fragmentReview(frag)...)
	r.Review = append(r.Review, legalityFailures(legal)...)
	r.Review = append(r.Review, reachFailures(reach)...)
	return r, nil
}

const ciConsistent = "与抽样波动一致"

// ciSummary counts the judged metrics and those outside their interval.
// With every theoretical value right, each metric is outside its 99%
// interval with probability 1%, so about 1% of them are expected outside;
// the verdict compares the count with the 99% upper bound of that
// binomial count.
func ciSummary(secs ...Section) Section {
	var m, k int64
	for _, s := range secs {
		for _, r := range s.Rows {
			m++
			if r[len(r)-1] == "false" {
				k++
			}
		}
	}
	const alpha = 0.01
	e := BinomialCI(m, k, alpha)
	upper := e.High * float64(m)
	verdict := ciConsistent
	if !e.Within && float64(k) > upper {
		verdict = "超出抽样波动"
	}
	return Section{Title: "区间判定汇总", Columns: []string{"metrics", "outside", "expected_outside", "upper_99", "verdict"},
		Rows: [][]string{{i64(m), i64(k), f64(float64(m) * alpha), f64(upper), verdict}}}
}

// tailWant is one grade moved from the regular table to the tail table.
type tailWant struct {
	stratum int
	soul    bool
	grade   int
	p       float64
}

func regularSection(p loot.Params, res []stratumResult) (Section, []tailWant, error) {
	s := Section{Title: "常规池：实测值、理论值与 99% 置信区间", Columns: estimateColumns}
	var tails []tailWant
	for i, x := range res {
		tp, _ := tierProfile(p, x.s.Ev.Tier)
		add := func(metric string, e Estimate) { s.Rows = append(s.Rows, estimateRow(x.s.Name, metric, e)) }
		add("equip.success", BinomialCI(x.t.equipRolls, x.t.equipHits, tp.EquipChance.Float64()))
		if x.t.soulRolls > 0 {
			add("soul.success", BinomialCI(x.t.soulRolls, x.t.soulHits, tp.SoulChance.Float64()))
		}
		add("material.success", BinomialCI(x.t.matRolls, x.t.matHits, tp.MaterialChance.Float64()))
		for gi, g := range p.Grades {
			pe := share(x.equipDist.Weights, gi)
			if pe > 0 && float64(x.t.equipment)*pe < MinTailHits {
				tails = append(tails, tailWant{stratum: i, grade: gi, p: pe})
			} else if pe > 0 || x.t.equipGrades[gi] > 0 {
				add("equip.grade."+string(g), BinomialCI(x.t.equipment, x.t.equipGrades[gi], pe))
			}
			ps := share(x.soulDist, gi)
			if x.t.soulRolls == 0 {
				continue
			}
			if ps > 0 && float64(x.t.souls)*ps < MinTailHits {
				tails = append(tails, tailWant{stratum: i, soul: true, grade: gi, p: ps})
			} else if ps > 0 || x.t.soulGrades[gi] > 0 {
				add("soul.grade."+string(g), BinomialCI(x.t.souls, x.t.soulGrades[gi], ps))
			}
		}
		exp, err := loot.ExpectedYield(p, x.s.Ev.Tier, x.s.Ev.Node, 1)
		if err != nil {
			return s, nil, err
		}
		m := x.t.stone.Judge(exp.SpiritStone)
		s.Rows = append(s.Rows, []string{x.s.Name, "spirit_stone.mean", i64(m.N), "", f64(m.Observed), f64(m.Theory), f64(m.Low), f64(m.High), strconv.FormatBool(m.Within)})
	}
	return s, tails, nil
}

func estimateRow(stratum, metric string, e Estimate) []string {
	return []string{stratum, metric, i64(e.Trials), i64(e.Hits), f64(e.Observed), f64(e.Theory), f64(e.Low), f64(e.High), strconv.FormatBool(e.Within)}
}

// tailSection samples the grade draw of each tail grade directly on the
// RNG_GEN grade step, enough draws for MinTailHits expected hits.
func tailSection(p loot.Params, res []stratumResult, wants []tailWant, in LootInput) Section {
	s := Section{Title: "尾部池：品阶抽取", Columns: estimateColumns}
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
		e := BinomialCI(n, hits, w.p)
		s.Rows = append(s.Rows, estimateRow(x.s.Name, fmt.Sprintf("%s.grade.%s (期望命中 %.0f)", kind, p.Grades[w.grade], float64(n)*w.p), e))
	}
	return s
}

func failures(s Section, what string) []string {
	var out []string
	for _, r := range s.Rows {
		if r[len(r)-1] == "false" {
			out = append(out, fmt.Sprintf("%s %s %s：实测 %s 不在理论值 %s 的 99%% 区间 [%s, %s]", what, r[0], r[1], r[4], r[5], r[6], r[7]))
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
