package main

import (
	"fmt"
	"io"
	"slices"
	"strings"
)

// ReportInput is what the Markdown report shows.
type ReportInput struct {
	Mode        string // offline or db
	Env         Env
	Result      Result
	Offline     *OfflineInfo
	GeneratedAt string
	Notes       []string
}

// WriteReport writes the Markdown report: verdict, method, the run, a
// summary per tier and every cell.
func WriteReport(w io.Writer, in ReportInput) {
	r := in.Result
	p := func(format string, a ...any) { fmt.Fprintf(w, format+"\n", a...) }
	p("# 掉落抽样核对报告（P2-D10）")
	p("")
	p("- 模式：%s", in.Mode)
	p("- 配置版本：%s；配置哈希：`%s`", in.Env.Version, in.Env.Rules.ConfigHash)
	if in.GeneratedAt != "" {
		p("- 生成时间：%s", in.GeneratedAt)
	}
	p("")
	writeVerdict(p, r)
	writeMethod(p, r)
	if in.Offline != nil {
		writeOffline(p, *in.Offline)
	}
	for _, n := range in.Notes {
		p("- %s", n)
	}
	writeTiers(p, r)
	writeLists(p, r)
	writeCells(p, r)
}

func writeVerdict(p func(string, ...any), r Result) {
	p("## 结论")
	p("")
	p("**%s**", r.Verdict)
	p("")
	p("- 结算：计入 %d 次死亡，无达标者的空结算 %d 次", r.Deaths, r.EmptyDeaths)
	p("- 比较格 %d：一致 %d，不一致 %d，样本不足 %d（未判定，不计入通过）", len(r.Cells), r.Consistent, r.Inconsistent, r.Insufficient)
	p("- 其中统计格 %d 项按同时 99%% 区间判定（z = %.4f），精确格 %d 项须逐次相等", r.M, r.Z, r.Exact)
	for _, e := range r.Errors {
		p("- 错误：%s", e)
	}
	if len(r.Excluded) > 0 {
		var ks []string
		for k := range r.Excluded {
			ks = append(ks, k)
		}
		slices.Sort(ks)
		for _, k := range ks {
			p("- 排除（来源分类或原因 %s）：%d 次死亡", k, r.Excluded[k])
		}
	}
	p("")
}

func writeMethod(p func(string, ...any), r Result) {
	p("## 方法")
	p("")
	p("- 基线：P0 蒙特卡洛（`shj-sim loot`，P0-D12/G06）所对照的同一组参考值，由同一份配置经同样的 `rules/loot`、`rules/item` 函数算出：层级行的抽取次数与成功率（10§9）、过滤后的品阶池（`GradePool`，10§10.1）、部位权重、自然资质档权重（07§5）、灵石期望（`ExpectedYield`，11§4）与修为。")
	p("- 统计口径（07_qa/02§6；DEC-2026-088，与 `shj-sim loot` 相同）：比例格判命中次数是否落在 n·p ± (z·√(n·p·(1−p)) + ½)；获得者份额格逐件概率可不同，按 Σp ± (z·√Σp(1−p) + ½)；灵石按样本方差 mean ± z·s/√n。")
	p("- 同时区间：Bonferroni。本报告 M = %d 项统计格，族错误率 α = %g 按项数均分，每项双侧 α/M，z = Φ⁻¹(1 − α/(2M)) = %.4f。", r.M, FamilyAlpha, r.Z)
	p("- 样本不足：期望命中或期望未命中少于 %d（07_qa/02§6 第 2 条），或均值样本少于 %d，标“样本不足”，不判定、不算通过。", MinHits, MinHits)
	p("- 精确格：每次死亡的各类抽取次数、修为总额、无达标者不抽取、获得者必须是达标者、首领共享池不随人数复制（同一死亡只留一名达标者重算，灵石修为总额与掉落不变）；概率为 0 或 1 的格也按精确判定。")
	p("- 分源：只统计来源分类恰为 `NATURAL` 的结算；含测试、GM、任务等来源的整份结算排除并单列（07_qa/02§6 第 6 条）。同一死亡事件出现两份结算报错。")
	p("")
}

func writeOffline(p func(string, ...any), o OfflineInfo) {
	p("## 离线抽样")
	p("")
	p("驱动游戏服的结算计划生成（`world/lootbind.go` 的 `lootPlanner`：默认 FIRST_HIT 加 CONTRIBUTION，经 `loot.Freeze` 冻结），不经过数据库。种子 %d；死亡事件 ID = 种子<<36 | (层+1)<<30 | (i+1)。尾部扩样上限每层 %d 次。", o.Seed, o.TailCap)
	p("")
	p("| 层级 | 怪物 | 节点 | 地图 | 归属 | 基础死亡 | 实际死亡 | 上限内达不到的尾部格 |")
	p("|---|---|---|---|---|---|---|---|")
	for _, s := range o.Strata {
		p("| %s | %s | %d | %s | %s | %d | %d | %s |", s.Tier, s.Monster, s.Node, s.MapID, s.Rule, s.Base, s.Deaths,
			strings.Join(s.Unreached, "；"))
	}
	p("")
	p("参与者：首攻层级 %d 持有有效首攻、%d 也参战但不归属；首领 %d、%d 按伤害 7400:2500 达标，%d 只补最后 1%% 不达标。", FighterA, FighterB, FighterA, FighterB, LastHitter)
	p("")
}

func writeTiers(p func(string, ...any), r Result) {
	p("## 各层汇总")
	p("")
	p("| 层级 | 层 | 一致 | 不一致 | 样本不足 |")
	p("|---|---|---|---|---|")
	type agg struct{ ok, bad, short int }
	order := []string{}
	byStratum := map[string]*agg{}
	for _, c := range r.Cells {
		k := c.Tier + "|" + stratumKey{c.Monster, c.Node, c.MapID}.String()
		if byStratum[k] == nil {
			byStratum[k] = &agg{}
			order = append(order, k)
		}
		switch c.Verdict {
		case CellConsistent:
			byStratum[k].ok++
		case CellInconsistent:
			byStratum[k].bad++
		case CellInsufficient:
			byStratum[k].short++
		}
	}
	for _, k := range order {
		tier, st, _ := strings.Cut(k, "|")
		a := byStratum[k]
		p("| %s | %s | %d | %d | %d |", tier, st, a.ok, a.bad, a.short)
	}
	p("")
}

func writeLists(p func(string, ...any), r Result) {
	for _, l := range []struct{ title, verdict string }{{"不一致的格", CellInconsistent}, {"样本不足的格", CellInsufficient}} {
		var rows []string
		for _, c := range r.Cells {
			if c.Verdict == l.verdict {
				rows = append(rows, c.describe())
			}
		}
		if len(rows) == 0 {
			continue
		}
		p("## %s", l.title)
		p("")
		for _, x := range rows {
			p("- %s", x)
		}
		p("")
	}
}

func writeCells(p func(string, ...any), r Result) {
	p("## 逐格结果")
	p("")
	p("| 层 | 层级 | 格 | 类型 | N | 命中 | 实测 | 基线 | 区间下限 | 区间上限 | 判定 |")
	p("|---|---|---|---|---|---|---|---|---|---|---|")
	for _, c := range r.Cells {
		low, high := "", ""
		if c.Kind != kindExact && c.Verdict != CellInsufficient {
			low, high = num(c.Low), num(c.High)
		}
		p("| %s | %s | %s | %s | %d | %d | %s | %s | %s | %s | %s |", stratumKey{c.Monster, c.Node, c.MapID}, c.Tier, c.Metric,
			c.Kind, c.N, c.Hits, num(c.Observed), num(c.Theory), low, high, c.Verdict)
	}
}
