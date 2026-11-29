package sim

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/forge"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
)

// extremeKit is the ruler body's SourceKit with real pieces: each piece's
// base, enhancement and affix sources come from item.InstanceSources with
// forge.EnhanceBonus; bare body, sets, souls, skills and mechanics are the
// ruler kit's (the assembly chain of make sim-combat).
type extremeKit struct{ bodyKit }

func (k extremeKit) Equipment(inst build.EquipmentInstance) ([]attr.Source, error) {
	bonus, err := forge.EnhanceBonus(k.e.Bundle.Forge.Params, inst.EnhanceLevel)
	if err != nil {
		return nil, err
	}
	return item.InstanceSources(k.e.Bundle.Item.Params, inst, bonus)
}

// extremeFighter assembles an extreme build through matrix.Assemble.
func (e *CombatEnv) extremeFighter(spec extremeSpec, id string, side int) (timeline.Combatant, error) {
	mk, ok := e.Kit.Manuals[spec.Manual]
	if !ok {
		return timeline.Combatant{}, fmt.Errorf("sim: unknown manual %s", spec.Manual)
	}
	lo, err := e.extremeLoadout(spec)
	if err != nil {
		return timeline.Combatant{}, err
	}
	kit := extremeKit{bodyKit{e: e, node: e.Ruler.Node, class: mk.Class, role: mk.Role, band: e.Extreme.Band, end: endMid}}
	return matrix.Assemble(e.Matrix, lo, kit, id, side)
}

// extremeSetup: key <build key>/<PVE|PVP>. PVE: the build against one
// unkillable single-tier monster for the PVE cell limit (the sustain run
// of the G3/G1 scan); PVP: the build against the G3 ruler body (the
// opponent of the G3 side of the scan), for the PVP EHP.
func (e *CombatEnv) extremeSetup(s runSpec) (timeline.Scenario, []timeline.Combatant, error) {
	i := strings.LastIndex(s.Key, "/")
	if i < 0 {
		return timeline.Scenario{}, nil, fmt.Errorf("sim: extreme run key %q", s.Key)
	}
	spec, err := parseExtremeKey(s.Key[:i])
	if err != nil {
		return timeline.Scenario{}, nil, err
	}
	scene := combat.SceneType(s.Key[i+1:])
	c, err := e.findCell(fmt.Sprintf("%s/%s/%s/1", spec.Manual, e.Extreme.Band, scene))
	if err != nil {
		return timeline.Scenario{}, nil, err
	}
	sc := e.scenario(kindExtreme, scene, c.TimeLimit, 1, s.Seed)
	a, err := e.extremeFighter(spec, "a", 0)
	if err != nil {
		return sc, nil, err
	}
	if scene != combat.ScenePVE {
		b, err := e.fighter(spec.Manual, e.Extreme.Band, endMid, "b", 1)
		return sc, []timeline.Combatant{a, b}, err
	}
	ms, err := e.monsters(e.Ruler.PVESingleTier, 1)
	if err != nil {
		return sc, nil, err
	}
	ms[0] = withStats(ms[0], map[attr.StatID]int64{attr.StatHPMax: unkillable})
	return sc, append([]timeline.Combatant{a}, ms...), nil
}

// extremeMetrics are a build's measured indicators.
type extremeMetrics struct {
	DPS, Recovery float64 // means over the PVE runs
	EHP           float64 // PVP panel indicator (23 §4.1)
	PVE, PVP      string  // replay IDs (last PVE run, the PVP run)
}

func (m extremeMetrics) get(x extremeMetric) float64 {
	switch x {
	case metricEHP:
		return m.EHP
	case metricRecovery:
		return m.Recovery
	}
	return m.DPS
}

// measure runs a build: seeds PVE runs when pve, one PVP run when pvp.
func (e *CombatEnv) measure(spec extremeSpec, o CombatOptions, seeds int, pve, pvp bool) (extremeMetrics, error) {
	var out extremeMetrics
	key := spec.Key()
	if pve {
		for i := range seeds {
			rs := runSpec{Kind: kindExtreme, Key: key + "/" + string(combat.ScenePVE), Seed: runSeed(o.Seed, key, i)}
			res, _, err := e.run(rs)
			if err != nil {
				return out, err
			}
			b := breakdownOf(res, "a")
			out.DPS += b.Metrics.DPS60
			out.Recovery += float64(b.Metrics.Recovery5)
			out.PVE = rs.ID()
		}
		out.DPS /= float64(seeds)
		out.Recovery /= float64(seeds)
	}
	if pvp {
		rs := runSpec{Kind: kindExtreme, Key: key + "/" + string(combat.ScenePVP), Seed: runSeed(o.Seed, key, seeds)}
		res, _, err := e.run(rs)
		if err != nil {
			return out, err
		}
		out.EHP, out.PVP = float64(breakdownOf(res, "a").Metrics.EHP), rs.ID()
	}
	return out, nil
}

// extremeSelectSeeds bounds the PVE runs per candidate while selecting.
const extremeSelectSeeds = 8

// objective is the metric an extreme is selected on: DPS for output and
// tempo, EHP for survival, the role's core metric for the role extreme.
func (e *CombatEnv) objective(m build.ManualID, k extremeKind) extremeMetric {
	switch k {
	case kindSurvival:
		return metricEHP
	case kindRole:
		if x, ok := e.Extreme.RoleMetric[e.Kit.Manuals[m].Role]; ok {
			return x
		}
	}
	return metricDPS
}

// selectExtreme picks the set layout, then a unique or loose piece for
// each loose slot in slot order, each step keeping the candidate with the
// highest objective (ties keep the earlier, so the result is stable).
func (e *CombatEnv) selectExtreme(m build.ManualID, c extremeCeiling, k extremeKind, o CombatOptions) (extremeBuild, error) {
	mk := e.Kit.Manuals[m]
	obj := e.objective(m, k)
	seeds := min(max(o.Seeds, 1), extremeSelectSeeds)
	score := func(s extremeSpec) (float64, error) {
		r, err := e.measure(s, o, seeds, obj != metricEHP, obj == metricEHP)
		return r.get(obj), err
	}
	ls, err := e.layouts(m, mk.Class)
	if err != nil {
		return extremeBuild{}, err
	}
	best := extremeSpec{Manual: m, Ceiling: c, Kind: k, GenSeed: o.Seed}
	bestV := -1.0
	for _, l := range ls {
		s := best
		s.Layout = l.ID
		v, err := score(s)
		if err != nil {
			return extremeBuild{}, err
		}
		if v > bestV {
			best, bestV = s, v
		}
	}
	if best, err = e.selectUniques(best, bestV, ls, score); err != nil {
		return extremeBuild{}, err
	}
	lo, err := e.extremeLoadout(best)
	return extremeBuild{Spec: best, Loadout: lo}, err
}

func (e *CombatEnv) selectUniques(best extremeSpec, bestV float64, ls []setLayout, score func(extremeSpec) (float64, error)) (extremeSpec, error) {
	l := ls[slices.IndexFunc(ls, func(x setLayout) bool { return x.ID == best.Layout })]
	class := e.Kit.Manuals[best.Manual].Class
	grade, err := e.ceilingGrade(best.Ceiling)
	if err != nil {
		return best, err
	}
	for _, s := range e.Bundle.Item.Params.Slots {
		if l.Sets[s.Slot] != "" {
			continue
		}
		for _, u := range e.Bundle.Item.Params.Uniques {
			if u.Slot != s.Slot || u.Effect == "" || (u.Class != "" && u.Class != class) || e.itemGradeOrder(grade) < e.itemGradeOrder(u.MinGrade) {
				continue
			}
			cand := best
			cand.Uniques = slices.DeleteFunc(slices.Clone(best.Uniques), func(x slotUnique) bool { return x.Slot == s.Slot })
			cand.Uniques = append(cand.Uniques, slotUnique{Slot: s.Slot, Unique: u.Unique})
			v, err := score(cand)
			if err != nil {
				return best, err
			}
			if v > bestV {
				best, bestV = cand, v
			}
		}
	}
	return best, nil
}
