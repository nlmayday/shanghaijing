package bind

import (
	"slices"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// matrixSet holds the combat matrix and duel duration parameters (ISS-115:
// kept as a parameter set until the P1 contract, DEC-2026-085).
const matrixSet = "COMBAT-MATRIX-V1"

// Matrix binds matrix.Params from COMBAT-MATRIX-V1, skill/manuals and
// combat/builds/build_band; a is the bound attribute package used to
// aggregate assembled loadouts. Manual roles, the duel bands and band ends
// and the matrix scenes have no field in the configuration (ISS-115) and
// are returned as gaps; Validate does not need them.
func Matrix(src Source, a attr.Params) (matrix.Params, []string, error) {
	c := &bctx{src: src}
	r, err := newSetReader(c, matrixSet)
	if err != nil {
		return matrix.Params{}, nil, err
	}
	p := matrix.Params{Attr: a, MonsterSpread: num.BPS(r.int("monster.spread_bps")), TableTolerance: num.BPS(r.int("table_tolerance_bps")),
		Static: matrix.StaticPlayer{KOverA: num.RatioFP(r.int("static_player.k_over_a_fp")), HitsPerSecond: num.RatioFP(r.int("static_player.hits_per_second_fp")),
			CritExpectation: num.RatioFP(r.int("static_player.crit_expectation_fp"))},
		Cells: matrix.CellSpec{GroupTargets: int(r.int("cells.group_targets")), PVELimit: num.Millis(r.int("cells.pve_limit_ms")),
			PVPLimit: num.Millis(r.int("cells.pvp_limit_ms"))},
		Duels: matrix.DuelSpec{Limit: num.Millis(r.int("duels.limit_ms"))},
		Short: durationLine(r, "short"), Long: durationLine(r, "long")}
	for _, id := range r.names("monster.", ".hp_fp") {
		k := "monster." + id
		p.Monsters = append(p.Monsters, matrix.MonsterTier{Tier: strings.ToUpper(id), HP: num.RatioFP(r.int(k + ".hp_fp")), DEF: num.RatioFP(r.int(k + ".def_fp")),
			Attack: num.RatioFP(r.int(k + ".atk_fp")), Interval: num.Millis(r.int(k + ".interval_ms")), Utilization: num.BPS(r.int(k + ".util_bps")), Players: r.int(k + ".players")})
	}
	long := stringsOf(r.ps.Params["duels.long_manual_ids"].Value)
	for _, m := range src.ActiveRows("skill/manuals") {
		id := asString(m["manual_id"])
		p.Manuals = append(p.Manuals, matrix.ManualInfo{Manual: build.ManualID(id), Class: build.ClassID(asString(m["class_id"])), LongDuel: slices.Contains(long, id)})
	}
	for _, b := range src.ActiveRows("combat/builds/build_band") {
		p.Cells.Bands = append(p.Cells.Bands, build.Band(asString(b["band_id"])))
	}
	c.gap("功法职责（23§4.2）、对局档位与档位端（攻/中/防）、矩阵场景没有配置字段（ISS-115），matrix.Params 对应部分为空")
	if err := r.err(); err != nil {
		return p, c.gaps, err
	}
	return p, c.gaps, p.Validate()
}

func durationLine(r *setReader, class string) matrix.DurationLine {
	k := "duration." + class
	return matrix.DurationLine{ObserveMin: num.Millis(r.int(k + ".observe_min_ms")), ObserveMax: num.Millis(r.int(k + ".observe_max_ms")),
		BlockMin: num.Millis(r.int(k + ".block_min_ms")), BlockMax: num.Millis(r.int(k + ".block_max_ms"))}
}
