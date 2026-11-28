package sim

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// ResourceBucket is the width of one resource-curve segment.
const ResourceBucket = num.Millis(10_000)

// Matrix is shj-sim matrix (P0-D11): the 128 cells of 07_qa/02 §4.1 with
// the nine records of every cell, and the G3/G1 scan of 23 §6.
func Matrix(e *CombatEnv, o CombatOptions) (Report, error) {
	res, err := MatrixCells(e, o)
	if err != nil {
		return Report{}, err
	}
	s := Section{Title: "128 格（07_qa/02§4.1）", Columns: append(append([]string{"cell", "role"}, matrixColumns...), "ttk_p90_s", "replay")}
	r := Report{Command: "matrix", Notes: append([]string{coverage(fmt.Sprintf("%d 功法 × %v × %v × 单体/群体 %d", len(e.Matrix.Manuals), e.Matrix.Cells.Bands,
		e.Matrix.Cells.Scenes, e.Matrix.Cells.GroupTargets), fmt.Sprintf("节点 %d", e.Ruler.Node), fmt.Sprintf("每格 1 个标尺实例 × %d 个种子", o.Seeds),
		"PVE 单体对手 "+e.Ruler.PVESingleTier+"，群体 "+e.Ruler.PVEGroupTier, e.loadoutNote())}, e.gapNotes()...)}
	for _, c := range res {
		s.Rows = append(s.Rows, c.row())
		if f := c.Failure(); f != "" {
			r.Review = append(r.Review, fmt.Sprintf("矩阵格 %s：%s（重放 %s）", c.Cell.ID, f, c.Replay))
		}
	}
	if err := checkRecords(s, matrixColumns); err != nil {
		return r, err
	}
	g, review, err := e.g3g1(o)
	if err != nil {
		return r, err
	}
	r.Sections = []Section{s, g}
	r.Review = append(r.Review, review...)
	return r, nil
}

// matrixColumns are the nine records (07_qa/02 §4.1: DPS、3 秒峰值、EHP、
// 5 秒恢复、60 秒控制、位移、资源曲线、TTK、失败原因).
var matrixColumns = []string{"dps", "burst_3", "ehp", "recovery_5", "control_60_ms", "mobility_60_mm", "resource_curve", "ttk_p50_s", "failure"}

// checkRecords fails when a record column is missing or any cell leaves a
// record empty.
func checkRecords(s Section, records []string) error {
	idx := make([]int, 0, len(records))
	for _, c := range records {
		i := slices.Index(s.Columns, c)
		if i < 0 {
			return fmt.Errorf("sim: %s: record %q missing", s.Title, c)
		}
		idx = append(idx, i)
	}
	for _, row := range s.Rows {
		for k, i := range idx {
			if i >= len(row) || row[i] == "" {
				return fmt.Errorf("sim: %s: cell %s has no %s", s.Title, row[0], records[k])
			}
		}
	}
	return nil
}

// CellSummary is one matrix cell over its runs: the nine records
// (07_qa/02 §4.1; scalars are P50 over the runs), the TTK percentiles and
// the failures with their replay IDs.
type CellSummary struct {
	Cell                   matrix.Cell
	Runs, Timeouts, Deaths int
	DPS                    float64 // effective DPS of the fight
	Burst3, EHP, Recovery5 int64
	Control60, Mobility60  int64
	Curve                  []int64       // mean mana spent per ResourceBucket
	TTK                    [4]num.Millis // P10, P50, P90, P99
	Replay                 string        // first failing run, else the last run
	FailedReplays          []string      // failing runs (at most maxListedReplays)
	// MPMax and MPRegenPerSecond are the attacker's mana pool and
	// regeneration, for the remaining-mana curve.
	MPMax            int64
	MPRegenPerSecond float64
}

// maxListedReplays bounds the failing replay IDs kept per cell.
const maxListedReplays = 20

// Failure is the cell's failure reason ("" when every run passed): PVE
// cells fail when the target survives the limit or the attacker dies, PVP
// cells when nobody dies within the limit.
func (c CellSummary) Failure() string {
	var why []string
	if c.Timeouts > 0 {
		why = append(why, fmt.Sprintf("超时 %d/%d", c.Timeouts, c.Runs))
	}
	if c.Deaths > 0 {
		why = append(why, fmt.Sprintf("阵亡 %d/%d", c.Deaths, c.Runs))
	}
	return strings.Join(why, "；")
}

// MatrixCells runs every cell (shj-sim matrix and the workbench's
// QueryCombatMatrix share it).
func MatrixCells(e *CombatEnv, o CombatOptions) ([]CellSummary, error) {
	cells := matrix.Cells(e.Matrix)
	return parallel(o, len(cells), func(i int) (CellSummary, error) { return e.matrixCell(cells[i], o) })
}

func (e *CombatEnv) matrixCell(c matrix.Cell, o CombatOptions) (CellSummary, error) {
	seeds := max(o.Seeds, 1)
	out := CellSummary{Cell: c, Runs: seeds}
	var dps []float64
	var burst, rec, ctl, mob []int64
	var ttk []num.Millis
	curve := map[int]int64{}
	for i := range seeds {
		spec := runSpec{Kind: kindMatrix, Key: c.ID, Seed: runSeed(o.Seed, c.ID, i)}
		res, cs, err := e.run(spec)
		if err != nil {
			return out, err
		}
		sub := subjectOf(c, i)
		b := breakdownOf(res, sub)
		me := subject(cs, sub)
		// the fight's effective DPS: the kernel's DPS_60 divides by the
		// full window, so a kill before 60 s would read as the target's HP
		dps = append(dps, float64(b.TotalDamage)/(float64(max(res.Duration, 1))/num.MillisPerSecond))
		burst, rec = append(burst, b.Metrics.Burst3), append(rec, b.Metrics.Recovery5)
		ctl, mob = append(ctl, int64(b.Metrics.Control60)), append(mob, int64(b.Metrics.Mobility60))
		out.EHP = b.Metrics.EHP
		out.MPMax = me.Panel.Stats[attr.StatMPMax].Effective
		out.MPRegenPerSecond = num.MulF(float64(out.MPMax), num.BPS(me.Panel.Stats[attr.StatMPRegen].Effective).Float64())
		ttk = append(ttk, res.Duration)
		addCurve(curve, res, me)
		failed := false
		switch {
		case res.EndReason == timeline.EndTimeout:
			out.Timeouts++
			failed = true
		case c.Scene == combat.ScenePVE && res.WinnerSide != 0:
			out.Deaths++
			failed = true
		}
		if failed && len(out.FailedReplays) < maxListedReplays {
			out.FailedReplays = append(out.FailedReplays, spec.ID())
		}
		if out.Replay == "" && (failed || i == seeds-1) {
			out.Replay = spec.ID()
		}
	}
	e.summarise(&out, dps, burst, rec, ctl, mob, ttk, curve)
	return out, nil
}

func (e *CombatEnv) summarise(out *CellSummary, dps []float64, burst, rec, ctl, mob []int64, ttk []num.Millis, curve map[int]int64) {
	sorted := sortedCopy(ttk)
	out.TTK = [4]num.Millis{nearestRank(sorted, 0.1), nearestRank(sorted, 0.5), nearestRank(sorted, 0.9), nearestRank(sorted, 0.99)}
	out.DPS = nearestRank(sortedCopy(dps), 0.5)
	out.Burst3, out.Recovery5 = nearestRank(sortedCopy(burst), 0.5), nearestRank(sortedCopy(rec), 0.5)
	out.Control60, out.Mobility60 = nearestRank(sortedCopy(ctl), 0.5), nearestRank(sortedCopy(mob), 0.5)
	n := int((out.Cell.TimeLimit + ResourceBucket - 1) / ResourceBucket)
	for i := range n {
		out.Curve = append(out.Curve, curve[i]/int64(out.Runs))
	}
}

// row is the cell's report row.
func (c CellSummary) row() []string {
	curve := make([]string, 0, len(c.Curve))
	for _, v := range c.Curve {
		curve = append(curve, i64(v))
	}
	failure := c.Failure()
	if failure == "" {
		failure = "-"
	}
	return []string{c.Cell.ID, c.Cell.Role, f1(c.DPS), i64(c.Burst3), i64(c.EHP), i64(c.Recovery5), i64(c.Control60), i64(c.Mobility60),
		strings.Join(curve, "/"), secs(c.TTK[1]), failure, secs(c.TTK[2]), c.Replay}
}

// subject is the combatant with the given ID.
func subject(cs []timeline.Combatant, id string) timeline.Combatant {
	for _, c := range cs {
		if c.ID == id {
			return c
		}
	}
	return cs[0]
}

// addCurve adds the attacker's mana spent per bucket (commits × contract
// cost, interrupts excluded) to curve.
func addCurve(curve map[int]int64, r timeline.Result, a timeline.Combatant) {
	cost := map[build.SkillID]int64{}
	for _, c := range a.SkillBar {
		cost[c.SkillID] = c.Cost
	}
	for _, ev := range r.Events {
		if ev.Kind == timeline.EventCommit && ev.Source == a.ID {
			curve[int(ev.At/ResourceBucket)] += cost[ev.Skill]
		}
	}
}

// g3g1 is the 23 §6 scan: per manual, G3 over G1 ruler of the sustained
// single-target PVE DPS (60 s on an unkillable single-tier monster) and of
// the PVP EHP, judged against band_ratio_limit.
func (e *CombatEnv) g3g1(o CombatOptions) (Section, []string, error) {
	lim := func(metric string) bind.RatioLimit {
		for _, l := range e.Ruler.RatioLimits {
			if l.Metric == metric {
				return l
			}
		}
		return bind.RatioLimit{}
	}
	dpsL, ehpL := lim("PVE_DPS"), lim("PVP_EHP")
	s := Section{Title: fmt.Sprintf("G3/G1 比值（23§6，%s/%s）", dpsL.Num, dpsL.Den), Columns: []string{"manual", "pve_dps_g1", "pve_dps_g3", "pve_dps_ratio", "pvp_ehp_ratio", "verdict"}}
	manuals := e.manualOrder()
	type ratioRow struct {
		row    []string
		review string
	}
	rows, err := parallel(o, len(manuals), func(i int) (ratioRow, error) {
		m := manuals[i]
		var dps, ehp [2]float64
		for j, band := range []build.Band{dpsL.Den, dpsL.Num} {
			d, h, err := e.sustain(m, band, o)
			if err != nil {
				return ratioRow{}, err
			}
			dps[j], ehp[j] = d, h
		}
		rd, re := dps[1]/dps[0], ehp[1]/ehp[0]
		verdict := "PASS"
		switch {
		case rd > dpsL.Block.Float64() || re > ehpL.Block.Float64():
			verdict = "BLOCKING"
		case rd > dpsL.Observe.Float64() || re > ehpL.Observe.Float64():
			verdict = "OBSERVE"
		case rd < dpsL.Floor.Float64() && re < ehpL.Floor.Float64():
			verdict = "BELOW_FLOOR"
		}
		out := ratioRow{row: []string{string(m), f1(dps[0]), f1(dps[1]), f4(rd), f4(re), verdict}}
		if verdict != "PASS" {
			out.review = fmt.Sprintf("%s G3/G1：PVE DPS %s、PVP EHP %s，%s（band_ratio_limit）", m, f4(rd), f4(re), verdict)
		}
		return out, nil
	})
	if err != nil {
		return s, nil, err
	}
	var review []string
	for _, r := range rows {
		s.Rows = append(s.Rows, r.row)
		if r.review != "" {
			review = append(review, r.review)
		}
	}
	return s, review, nil
}

// sustain returns the mean sustained PVE DPS of a band's ruler and its PVP
// EHP (the panel indicator of 23 §4.1).
func (e *CombatEnv) sustain(m build.ManualID, band build.Band, o CombatOptions) (dps, ehp float64, err error) {
	key := fmt.Sprintf("%s/%s/%s/1", m, band, combat.ScenePVE)
	seeds := max(o.Seeds, 1)
	for i := range seeds {
		res, _, err := e.run(runSpec{Kind: kindSustain, Key: key, Seed: runSeed(o.Seed, key, i)})
		if err != nil {
			return 0, 0, err
		}
		dps += breakdownOf(res, "a").Metrics.DPS60
	}
	pvp, _, err := e.run(runSpec{Kind: kindMatrix, Key: fmt.Sprintf("%s/%s/%s/1", m, band, combat.ScenePVP), Seed: runSeed(o.Seed, key, seeds)})
	if err != nil {
		return 0, 0, err
	}
	return dps / float64(seeds), float64(breakdownOf(pvp, "a").Metrics.EHP), nil
}
