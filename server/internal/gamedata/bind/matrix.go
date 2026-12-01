package bind

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// matrixSet holds the combat matrix and duel duration parameters (ISS-115:
// kept as a parameter set until the P1 contract, DEC-2026-085).
const matrixSet = "COMBAT-MATRIX-V1"

// Matrix binds matrix.Params from COMBAT-MATRIX-V1, skill/manuals,
// combat/builds/build_band and build_recommendation (manual roles, 23 §4.2);
// a is the bound attribute package used to aggregate assembled loadouts.
// The matrix scenes (07_qa/02 §4.1) and the duel bands and band ends
// (04 §3.1) are COMBAT-MATRIX-V1 cells.scenes, duels.bands, duels.ends.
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
		Duels: matrix.DuelSpec{Limit: num.Millis(r.int("duels.limit_ms")), FarStart: r.metres("duels.far_start_m")},
		Short: durationLine(r, "short"), Long: durationLine(r, "long")}
	for _, id := range r.names("monster.", ".hp_fp") {
		k := "monster." + id
		p.Monsters = append(p.Monsters, matrix.MonsterTier{Tier: strings.ToUpper(id), HP: num.RatioFP(r.int(k + ".hp_fp")), DEF: num.RatioFP(r.int(k + ".def_fp")),
			Attack: num.RatioFP(r.int(k + ".atk_fp")), Interval: num.Millis(r.int(k + ".interval_ms")), Utilization: num.BPS(r.int(k + ".util_bps")), Players: r.int(k + ".players")})
	}
	long := stringsOf(r.ps.Params["duels.long_manual_ids"].Value)
	roles := map[string]string{}
	for _, b := range src.ActiveRows("combat/builds/build_recommendation") {
		roles[asString(b["manual_id"])] = asString(b["role_id"])
	}
	for _, m := range src.ActiveRows("skill/manuals") {
		id := asString(m["manual_id"])
		if roles[id] == "" {
			c.gap("build_recommendation 没有 %s 的职责", id)
		}
		p.Manuals = append(p.Manuals, matrix.ManualInfo{Manual: build.ManualID(id), Class: build.ClassID(asString(m["class_id"])), Role: roles[id], LongDuel: slices.Contains(long, id)})
	}
	for _, b := range src.ActiveRows("combat/builds/build_band") {
		p.Cells.Bands = append(p.Cells.Bands, build.Band(asString(b["band_id"])))
	}
	for _, s := range r.strs("cells.scenes") {
		p.Cells.Scenes = append(p.Cells.Scenes, combat.SceneType(s))
	}
	for _, b := range r.strs("duels.bands") {
		p.Duels.Bands = append(p.Duels.Bands, build.Band(b))
	}
	for _, e := range r.strs("duels.ends") {
		p.Duels.Ends = append(p.Duels.Ends, matrix.BandEnd(e))
	}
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

// strs reads a list parameter; a missing key fails the binding.
func (r *setReader) strs(key string) []string {
	p, ok := r.ps.Params[key]
	if !ok {
		r.miss = append(r.miss, key)
	}
	return stringsOf(p.Value)
}

// metres reads a _m parameter as millimetres; a missing or malformed key
// fails the binding.
func (r *setReader) metres(key string) num.Millimetres {
	p, ok := r.ps.Params[key]
	mm, err := metresToMillimetres(p.Value)
	if !ok || p.Type != "_m" || err != nil {
		r.miss = append(r.miss, key)
		return 0
	}
	return num.Millimetres(mm)
}

// metresList reads a _m list parameter as millimetres.
func (r *setReader) metresList(key string) []num.Millimetres {
	p, ok := r.ps.Params[key]
	vs, isList := p.Value.([]any)
	if !ok || p.Type != "_m" || !isList || len(vs) == 0 {
		r.miss = append(r.miss, key)
		return nil
	}
	out := make([]num.Millimetres, 0, len(vs))
	for _, v := range vs {
		mm, err := metresToMillimetres(v)
		if err != nil {
			r.miss = append(r.miss, key)
			return nil
		}
		out = append(out, num.Millimetres(mm))
	}
	return out
}

// MatrixRulerParams are the matrix inputs the A-line matrix.Params has no
// field for: the matrix node, the PVE opponents, the 23 §6 ruler equipment
// coefficients, the 23 §6 attribute bands (band_attribute_range) and the
// base crit of 05 §2.1 that every assembled body carries.
type MatrixRulerParams struct {
	Node                        build.Node
	PVESingleTier, PVEGroupTier string
	// Equip is the ruler equipment coefficient (attack, HP, defense) per
	// band; G0 has no ruler (23 §6).
	Equip    map[build.Band][3]num.RatioFP
	Ranges   []AttrRange
	CritBase num.BPS
	CritMult num.BPS
	// RatioLimits are the band_ratio_limit rows (23 §6 G3/G1 lines).
	RatioLimits []RatioLimit
	Rotation    RotationParams
	// Estimates are the 04 §3.1 table cells whose static estimator inputs
	// are complete; a duel not listed has no static estimate (ISS-102).
	Estimates []DuelEstimateCell
	// Terrain is the duel field of the positional scenarios (04 §10.3; the
	// geometry is a placeholder until the design gives one, ISS-175).
	Terrain TerrainParams
	// FarStartSensitivity are the far-start distances of the CBT-B05
	// sensitivity row (DEC-2026-106⑦: 6, 10, 14 m).
	FarStartSensitivity []num.Millimetres
	// B05 are the CBT-B05 judgement lines.
	B05 B05Lines
}

// B05Lines are the CBT-B05 lines (COMBAT-MATRIX-V1 b05.*): the same-band
// target and hard limit of a pair's win rate and the most soft-counter
// exceptions a manual may have (DEC-2026-105①②④), and the 23 §9.2
// cross-tier references against G1, recorded only (DEC-2026-105⑤).
type B05Lines struct {
	TargetMin, TargetMax num.BPS
	HardMin, HardMax     num.BPS
	MaxSoft              int
	CrossMax             map[build.Band]num.BPS
	// TeamFirstKillMin and TeamWipeMax are the proposed 5v5 lines
	// (DEC-2026-106⑧, ISS-131), recorded only in P1.
	TeamFirstKillMin, TeamWipeMax num.Millis
}

// TerrainParams are the placeholder geometry of the three duel terrains
// (COMBAT-MATRIX-V1 terrain.*; ISS-175): a square field of half side
// FieldHalf centred on the midpoint, one obstacle box of half extents
// ObstacleHalfX × ObstacleHalfY on the midpoint (obstacle terrain) and an
// objective circle of ObjectiveRadius on the midpoint (objective terrain).
type TerrainParams struct {
	FieldHalf                    num.Millimetres
	ObstacleHalfX, ObstacleHalfY num.Millimetres
	ObjectiveRadius              num.Millimetres
}

// DuelEstimateCell is one ordered duel cell of the 04 §3.1 table with the
// inputs of the static estimator.
type DuelEstimateCell struct {
	Name               string
	Attacker, Defender build.ManualID
	Band               build.Band
	End                matrix.BandEnd
	Input              matrix.DuelEstimate
}

// RatioLimit is one band_ratio_limit row.
type RatioLimit struct {
	Metric                string // PVE_DPS, PVP_EHP
	Num, Den              build.Band
	Observe, Block, Floor num.RatioFP
}

// RotationParams are the 60 s dummy judgement inputs (04 §9, §9.1).
type RotationParams struct {
	Reference            build.ManualID
	Static               map[build.ManualID]num.RatioFP // §9.1 coefficient per second
	Targets              map[build.ManualID][2]num.BPS  // sustained DPS share of the reference, min–max
	ThreeAxisOutput      num.BPS                        // output share above which the three-axis rule applies
	ThreeAxisControlRank int                            // "top-N control coverage"
}

// AttrRange is one band_attribute_range row; Role "" applies to every role.
type AttrRange struct {
	Band     build.Band
	Role     string
	Axis     string // ATK, HP, DEF
	Min, Max num.RatioFP
}

// Range returns the band's range on an axis for a role (a role row first,
// else the band's all-role row).
func (p MatrixRulerParams) Range(b build.Band, role, axis string) (lo, hi num.RatioFP, ok bool) {
	for _, pass := range []string{role, ""} {
		for _, r := range p.Ranges {
			if r.Band == b && r.Role == pass && r.Axis == axis {
				return r.Min, r.Max, true
			}
		}
	}
	return 0, 0, false
}

// MatrixRuler binds MatrixRulerParams from COMBAT-MATRIX-V1,
// COMBAT-COMBAT-RULES-V1 and combat/builds/band_attribute_range.
func MatrixRuler(src Source) (MatrixRulerParams, error) {
	c := &bctx{src: src}
	r, err := newSetReader(c, matrixSet)
	if err != nil {
		return MatrixRulerParams{}, err
	}
	p := MatrixRulerParams{Node: build.Node(r.int("cells.node")), PVESingleTier: strings.ToUpper(r.str("cells.pve_single_tier")),
		PVEGroupTier: strings.ToUpper(r.str("cells.pve_group_tier")), Equip: map[build.Band][3]num.RatioFP{}}
	for _, band := range r.names("ruler.", ".equip_atk_fp") {
		k := "ruler." + band
		p.Equip[build.Band(strings.ToUpper(band))] = [3]num.RatioFP{num.RatioFP(r.int(k + ".equip_atk_fp")), num.RatioFP(r.int(k + ".equip_hp_fp")), num.RatioFP(r.int(k + ".equip_def_fp"))}
	}
	p.Rotation = RotationParams{Reference: build.ManualID(r.str("rotation.reference_manual")), Static: map[build.ManualID]num.RatioFP{},
		Targets: map[build.ManualID][2]num.BPS{}, ThreeAxisOutput: num.BPS(r.int("rotation.three_axis.output_bps")),
		ThreeAxisControlRank: int(r.int("rotation.three_axis.control_rank"))}
	for _, m := range r.names("rotation.static.", "_fp") {
		p.Rotation.Static[build.ManualID(m)] = num.RatioFP(r.int("rotation.static." + m + "_fp"))
	}
	for _, m := range r.names("rotation.target.", ".min_bps") {
		k := "rotation.target." + m
		p.Rotation.Targets[build.ManualID(m)] = [2]num.BPS{num.BPS(r.int(k + ".min_bps")), num.BPS(r.int(k + ".max_bps"))}
	}
	p.Estimates = bindEstimates(r)
	p.Terrain = TerrainParams{FieldHalf: r.metres("terrain.field_half_m"), ObstacleHalfX: r.metres("terrain.obstacle_half_x_m"),
		ObstacleHalfY: r.metres("terrain.obstacle_half_y_m"), ObjectiveRadius: r.metres("terrain.objective_radius_m")}
	p.FarStartSensitivity = r.metresList("duels.far_start_sensitivity_m")
	p.B05 = B05Lines{TargetMin: num.BPS(r.int("b05.target_min_bps")), TargetMax: num.BPS(r.int("b05.target_max_bps")),
		HardMin: num.BPS(r.int("b05.hard_min_bps")), HardMax: num.BPS(r.int("b05.hard_max_bps")), MaxSoft: int(r.int("b05.max_soft_exceptions")),
		CrossMax: map[build.Band]num.BPS{}, TeamFirstKillMin: num.Millis(r.int("b05.team.first_kill_p50_min_ms")),
		TeamWipeMax: num.Millis(r.int("b05.team.wipe_p90_max_ms"))}
	for _, b := range r.names("b05.cross.", "_max_bps") {
		p.B05.CrossMax[build.Band(strings.ToUpper(b))] = num.BPS(r.int("b05.cross." + b + "_max_bps"))
	}
	if err := r.err(); err != nil {
		return p, err
	}
	for _, row := range src.ActiveRows("combat/builds/band_ratio_limit") {
		p.RatioLimits = append(p.RatioLimits, RatioLimit{Metric: asString(row["metric"]), Num: build.Band(asString(row["numerator_band_id"])),
			Den: build.Band(asString(row["denominator_band_id"])), Observe: num.RatioFP(intOf(row, "observation_fp")),
			Block: num.RatioFP(intOf(row, "blocking_fp")), Floor: num.RatioFP(intOf(row, "floor_fp"))})
	}
	res := Resolver{Src: src}
	base, err := res.Int("param:COMBAT-COMBAT-RULES-V1/crit.base_rate")
	if err != nil {
		return p, err
	}
	mult, err := res.Int("param:COMBAT-COMBAT-RULES-V1/crit.damage_multiplier")
	if err != nil {
		return p, err
	}
	p.CritBase, p.CritMult = num.BPS(base), num.BPS(mult)
	for _, row := range src.ActiveRows("combat/builds/band_attribute_range") {
		axis := asString(row["axis"])
		if axis != "ATK" && axis != "HP" && axis != "DEF" {
			continue // G2/G3 core-metric rows are ratios to G1, not panel bands
		}
		p.Ranges = append(p.Ranges, AttrRange{Band: build.Band(asString(row["band_id"])), Role: asString(row["role_id"]), Axis: axis,
			Min: num.RatioFP(intOf(row, "min_fp")), Max: num.RatioFP(intOf(row, "max_fp"))})
	}
	if len(p.Ranges) == 0 {
		return p, fmt.Errorf("combat/builds/band_attribute_range: no attribute rows")
	}
	return p, nil
}
