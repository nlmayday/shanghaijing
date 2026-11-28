package sim

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// The P0-D14 parameter grid after DEC-2026-095 crosses each band's real set
// piece floor with the elite-and-above set replacement rate. Like the rest
// of the condition analysis it only reads the configuration: the grid
// values are applied to copies of the input, never to rules or data.

// GridMinTrue are the real set piece floors the grid tries per band.
var GridMinTrue = map[build.Band][]int{build.BandG2: {0, 1, 2}, build.BandG3: {2, 3, 4}}

// GridSetBPS are the set replacement rates the grid tries; the first one
// is the reference for the unique supply change (10%, the rate before
// DEC-2026-097).
var GridSetBPS = []int64{1000, 2000, 3000}

// sourcePaths maps graduation sources to source_contribution_target
// path_id (23 §7.4); teaching items have no path.
var sourcePaths = [nSrc]string{"FIELD", "CAVE_ELITE_REGION_BOSS", "CAVE_ELITE_REGION_BOSS", "CAVE_ELITE_REGION_BOSS",
	"RAID_WORLD_EVENT", "TRADE_CRAFT", ""}

// gridPaths is the report order of the paths.
var gridPaths = []string{"FIELD", "CAVE_ELITE_REGION_BOSS", "RAID_WORLD_EVENT", "TRADE_CRAFT"}

func readSourceTargets(src bind.Source) map[build.Band]map[string][2]float64 {
	out := map[build.Band]map[string][2]float64{}
	for _, r := range src.ActiveRows("combat/builds/source_contribution_target") {
		b := build.Band(str(r["band_id"]))
		if out[b] == nil {
			out[b] = map[string][2]float64{}
		}
		out[b][str(r["path_id"])] = [2]float64{float64(cfgInt(r["min_bps"])) / num.BPSScale, float64(cfgInt(r["max_bps"])) / num.BPSScale}
	}
	return out
}

// pathShares sums the graduation source shares by 23 §7.4 path.
func pathShares(sources map[string]float64) map[string]float64 {
	out := map[string]float64{}
	for k := range nSrc {
		if s, ok := sources[srcNames[k]]; ok && sourcePaths[k] != "" {
			out[sourcePaths[k]] += s
		}
	}
	return out
}

// sourceDeviation is the points (percent) the paths lie outside their
// ranges, summed; a path without a share counts as 0%.
func sourceDeviation(shares map[string]float64, targets map[string][2]float64) float64 {
	dev := 0.0
	for p, r := range targets {
		s := shares[p]
		switch {
		case s < r[0]:
			dev += r[0] - s
		case s > r[1]:
			dev += s - r[1]
		}
	}
	return dev * 100
}

// gridCopy copies the parts of the input a variant may change.
func gridCopy(ci CondInput) (CondInput, GradScenario) {
	c := ci
	c.Grad.Cond.Bands = cloneBands(ci.Grad.Cond.Bands)
	c.Grad.Bands = slices.Clone(ci.Grad.Bands)
	c.Grad.Loot.SetSources = slices.Clone(ci.Grad.Loot.SetSources)
	return c, BaseGradScenario()
}

// gridVariant sets a band's real set piece floor and the set chance.
func gridVariant(minTrue int, bps int64) condVariant {
	return condVariant{name: fmt.Sprintf("g:min_true_%d+set_chance_%dbps", minTrue, bps),
		apply: func(c *CondInput, sc *GradScenario, b build.Band) {
			for i := range c.Grad.Bands {
				if c.Grad.Bands[i].Band == b {
					c.Grad.Bands[i].MinTrueSet = minTrue
				}
			}
			sc.SetChanceBPS = bps
		}}
}

// uniquePerHour is one character's own unique draws per effective hour.
func (cw *condWorld) uniquePerHour() float64 {
	t := 0.0
	for _, x := range cw.supply() {
		t += x.uni
	}
	return t
}

// gridCell is one grid point's numbers.
type gridCell struct {
	all     CondRow
	shares  map[string]float64
	dev     float64
	uniques float64
}

func runGridCell(ci CondInput, b build.Band, minTrue int, bps int64) (gridCell, error) {
	c, sc := gridCopy(ci)
	gridVariant(minTrue, bps).apply(&c, &sc, b)
	cr, err := CondCycles(c, sc, b)
	if err != nil {
		return gridCell{}, err
	}
	bd, err := c.Grad.band(b)
	if err != nil {
		return gridCell{}, err
	}
	gr, err := GraduationCycles(c.Grad, sc, []GradTarget{{Band: b, Realm: bd.JudgeRealm, Kind: TargetFull}})
	if err != nil {
		return gridCell{}, err
	}
	sh := pathShares(gr[0].Sources)
	s0 := sc
	s0.TradeBPS = 0
	cw, err := newCondWorldBand(c, s0, b)
	if err != nil {
		return gridCell{}, err
	}
	return gridCell{all: cr.Rows[condMasks-1], shares: sh, dev: sourceDeviation(sh, ci.Grad.Cond.SourceTargets[b]), uniques: cw.uniquePerHour()}, nil
}

// GraduationGrid is shj-sim graduation-grid: every grid point's six
// condition hours (trade 40%), 23 §7.4 path shares on the graduation model
// and the hourly unique supply against the configured rate.
func GraduationGrid(ci CondInput) (Report, error) {
	r := Report{Command: "graduation-grid", Notes: append(condNotes(ci),
		"网格：真套装件下限 × 精英及以上套装替换率，只在分析副本里改 build_band.min_true_set_pieces 与替换率，不动配置与规则默认值。来源占比取 graduation 同一组参数（与六条件同一判定，DEC-2026-099）；偏离为各路径超出 source_contribution_target 区间的百分点之和。唯一装备供给为每角色每小时自掉（交易 0%），对照替换率 10%。")}
	s := Section{Title: "参数网格（全部六条件 P50/P90 有效小时，交易 40%）",
		Columns: []string{"band", "set_chance", "min_true", "all_p50", "all_p90", "reached", "field", "cave_elite_region", "raid_world", "trade_craft", "deviation_points", "unique_per_h", "unique_vs_10pct"}}
	for _, b := range condBands {
		ref := 0.0
		for _, bps := range GridSetBPS {
			for _, n := range GridMinTrue[b] {
				g, err := runGridCell(ci, b, n, bps)
				if err != nil {
					return r, fmt.Errorf("sim: grid %s min_true %d set %d: %w", b, n, bps, err)
				}
				if ref == 0 {
					ref = g.uniques
				}
				s.Rows = append(s.Rows, paramGridRow(b, bps, n, g, ref))
			}
		}
	}
	r.Sections = []Section{s}
	return r, nil
}

func paramGridRow(b build.Band, bps int64, n int, g gridCell, ref float64) []string {
	row := []string{string(b), pctText(bps), fmt.Sprint(n), condPct(g.all.Hours.P50), condPct(g.all.Hours.P90), fmt.Sprintf("%.4f", g.all.Reached)}
	for _, p := range gridPaths {
		row = append(row, fmt.Sprintf("%.1f%%", g.shares[p]*100))
	}
	rel := "-"
	if ref > 0 {
		rel = fmt.Sprintf("%+.1f%%", (g.uniques/ref-1)*100)
	}
	return append(row, fmt.Sprintf("%.1f", g.dev), fmt.Sprintf("%.5f", g.uniques), rel)
}
