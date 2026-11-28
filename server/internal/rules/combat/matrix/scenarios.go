package matrix

import (
	"fmt"
	"math"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Cell is one cell of the 128-cell matrix (07_qa/02 §4.1).
type Cell struct {
	ID          string
	Manual      build.ManualID
	Class       build.ClassID
	Role        string
	Band        build.Band
	Scene       combat.SceneType
	TargetCount int
	TimeLimit   num.Millis
	Policy      timeline.PolicyKind
}

// Cells enumerates manuals × bands × scenes × single/group targets.
func Cells(p Params) []Cell {
	var out []Cell
	for _, m := range p.Manuals {
		for _, b := range p.Cells.Bands {
			for _, s := range p.Cells.Scenes {
				limit := p.Cells.PVELimit
				if s != combat.ScenePVE {
					limit = p.Cells.PVPLimit
				}
				for _, n := range []int{1, p.Cells.GroupTargets} {
					out = append(out, Cell{
						ID:     fmt.Sprintf("%s/%s/%s/%d", m.Manual, b, s, n),
						Manual: m.Manual, Class: m.Class, Role: m.Role, Band: b, Scene: s,
						TargetCount: n, TimeLimit: limit, Policy: timeline.PolicyFullRhythm,
					})
				}
			}
		}
	}
	return out
}

// DuelClass is the duration class of a duel (DEC-2026-012).
type DuelClass string

// Duel classes.
const (
	DuelShort DuelClass = "SHORT"
	DuelLong  DuelClass = "LONG"
)

// Classify: long whenever either side is a body cultivator or 回春.
func Classify(p Params, a, b build.ManualID) DuelClass {
	if p.manual(a).LongDuel || p.manual(b).LongDuel {
		return DuelLong
	}
	return DuelShort
}

// Duel is one ordered duel of the PVP duration study (04 §3.1, §10.3).
type Duel struct {
	A, B      build.ManualID
	Band      build.Band
	End       BandEnd
	Class     DuelClass
	TimeLimit num.Millis
}

// DuelPairs enumerates bands × band ends × ordered manual pairs (mirrors
// included).
func DuelPairs(p Params) []Duel {
	var out []Duel
	for _, b := range p.Duels.Bands {
		for _, e := range p.Duels.Ends {
			for _, x := range p.Manuals {
				for _, y := range p.Manuals {
					out = append(out, Duel{A: x.Manual, B: y.Manual, Band: b, End: e, Class: Classify(p, x.Manual, y.Manual), TimeLimit: p.Duels.Limit})
				}
			}
		}
	}
	return out
}

// PeriodicShield is a self shield recast on cooldown (PVP value).
type PeriodicShield struct {
	HPShare  num.BPS
	Cooldown num.Millis
}

// DuelEstimate is the input of the 04 §3.1 static estimator: the attacker's
// offence relative to the anchors and the defender's survival.
type DuelEstimate struct {
	AnchorAttack, AnchorHP, AnchorDefense, K int64
	Attack                                   num.RatioFP // attacker attack / anchor
	HP, Defense                              num.RatioFP // defender HP and defense / anchors
	Pen                                      num.BPS     // attacker percent penetration
	CritExpectation                          num.RatioFP
	Scene                                    num.RatioFP // PVP damage coefficient
	CoefPerSecond                            num.RatioFP // attacker manual coefficient per second
	Mitigation                               num.RatioFP // defender average reduction factor
	Shields                                  []PeriodicShield
}

// DuelResult is the estimated kill time.
type DuelResult struct {
	Seconds       float64
	DPS           float64
	DamagePerCoef float64
	ShieldTotal   float64
}

// EstimateDuel reproduces 04 §3.1: damage per 1.0 coefficient = attack ×
// K/(K + defense × (1 − pen)) × crit expectation × scene; effective DPS =
// coefficient/s × that × mitigation; time = (HP + shields cast within the
// time) / DPS, where each shield is cast ceil(T / cooldown) times — solved
// by fixed-point iteration.
func EstimateDuel(p Params, in DuelEstimate) (DuelResult, error) {
	if in.K <= 0 || in.AnchorHP <= 0 || in.CoefPerSecond <= 0 {
		return DuelResult{}, fmt.Errorf("%w: estimator anchors", ErrInvalid)
	}
	atk := num.MulF(float64(in.AnchorAttack), in.Attack.Float64())
	def := num.ProductF(float64(in.AnchorDefense), in.Defense.Float64(), num.BPS(num.BPSScale-int64(in.Pen)).Float64())
	perCoef := num.ProductF(atk, float64(in.K)/(float64(in.K)+def), in.CritExpectation.Float64(), in.Scene.Float64())
	dps := num.ProductF(in.CoefPerSecond.Float64(), perCoef, in.Mitigation.Float64())
	hp := num.MulF(float64(in.AnchorHP), in.HP.Float64())
	t := hp / dps
	var shields float64
	for range 100 {
		shields = 0
		for _, s := range in.Shields {
			casts := math.Ceil(t * num.MillisPerSecond / float64(s.Cooldown))
			shields += num.ProductF(casts, s.HPShare.Float64(), hp)
		}
		next := (hp + shields) / dps
		if next == t {
			break
		}
		t = next
	}
	return DuelResult{Seconds: t, DPS: dps, DamagePerCoef: perCoef, ShieldTotal: shields}, nil
}

// TableCell is one design-table cell with the estimator input behind it.
type TableCell struct {
	Name  string
	Want  float64 // seconds in the design table
	Input DuelEstimate
}

// CellDiff is one compared cell.
type CellDiff struct {
	Name      string
	Want, Got float64
	Deviation float64 // got / want − 1
}

// TableDiffs lists compared cells and those beyond the tolerance; the list
// goes to the coordinator and never changes the expectations.
type TableDiffs struct {
	Checked []CellDiff
	Over    []CellDiff
}

// CompareTable runs the estimator on each cell and lists the deviations
// above Params.TableTolerance.
func CompareTable(cells []TableCell, p Params) TableDiffs {
	var out TableDiffs
	for _, c := range cells {
		r, err := EstimateDuel(p, c.Input)
		d := CellDiff{Name: c.Name, Want: c.Want, Got: r.Seconds, Deviation: r.Seconds/c.Want - 1}
		out.Checked = append(out.Checked, d)
		if err != nil || math.Abs(d.Deviation) > p.TableTolerance.Float64() {
			out.Over = append(out.Over, d)
		}
	}
	return out
}

// RulerTerms are the four factors of the 23 §6 DPS recomputation.
type RulerTerms struct {
	Rotation, Attack, DefenseMult, Crit float64
}

// DPSRatio is the 23 §6 G3/G1 DPS recomputation: the product of the ratios
// of rotation, attack, defense multiplier and crit expectation.
func DPSRatio(g1, g3 RulerTerms) float64 {
	return num.ProductF(g3.Rotation/g1.Rotation, g3.Attack/g1.Attack, g3.DefenseMult/g1.DefenseMult, g3.Crit/g1.Crit)
}

// EHPRatio is the 23 §6 G3/G1 EHP recomputation: HP × (1 + D/K × defense)
// of G3 over that of G1.
func EHPRatio(hp1, def1, hp3, def3, dOverK float64) float64 {
	return num.MulF(hp3, 1+num.MulF(dOverK, def3)) / num.MulF(hp1, 1+num.MulF(dOverK, def1))
}

// Verdict is a duration judgement.
type Verdict string

// Verdicts (00 §9 #1).
const (
	VerdictPass    Verdict = "PASS"
	VerdictObserve Verdict = "OUTSIDE_OBSERVATION"
	VerdictBlock   Verdict = "BLOCKING"
)

// Judgement is the verdict with the percentiles it read.
type Judgement struct {
	Verdict  Verdict
	P50, P90 num.Millis
}

func percentile(sorted []num.Millis, q float64) num.Millis {
	i := int(math.Ceil(q*float64(len(sorted)))) - 1
	return sorted[min(max(i, 0), len(sorted)-1)]
}

// Judge classifies a duration distribution (P50 and P90, nearest rank)
// against the class's lines: blocking if either is beyond a blocking line,
// outside the observation line if either leaves it, else pass.
func Judge(p Params, class DuelClass, samples []num.Millis) (Judgement, error) {
	if len(samples) == 0 {
		return Judgement{}, fmt.Errorf("%w: empty duration distribution", ErrInvalid)
	}
	line := p.Short
	if class == DuelLong {
		line = p.Long
	}
	s := slices.Clone(samples)
	slices.Sort(s)
	j := Judgement{P50: percentile(s, 0.5), P90: percentile(s, 0.9), Verdict: VerdictPass}
	for _, v := range []num.Millis{j.P50, j.P90} {
		switch {
		case (line.BlockMin > 0 && v < line.BlockMin) || v > line.BlockMax:
			j.Verdict = VerdictBlock
		case (v < line.ObserveMin || v > line.ObserveMax) && j.Verdict == VerdictPass:
			j.Verdict = VerdictObserve
		}
	}
	return j, nil
}
