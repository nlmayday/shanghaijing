package sim

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// CombatEnv is the input of the combat simulations (shj-sim matrix, duel,
// rotation, replay; P0-D11) bound from one snapshot: the timeline kit, the
// A-line matrix parameters and the ruler parameters.
type CombatEnv struct {
	Bundle bind.Bundle
	Kit    bind.TimelineKit
	Matrix matrix.Params
	Ruler  bind.MatrixRulerParams
	// Gaps lists what the simulation leaves out because the configuration
	// or the kernel has no field or mechanism for it.
	Gaps []string
}

// NewCombatEnv binds the combat simulation input.
func NewCombatEnv(src bind.Source, b bind.Bundle) (*CombatEnv, error) {
	kit, kgaps, err := bind.Timeline(src, b)
	if err != nil {
		return nil, err
	}
	mp, mgaps, err := bind.Matrix(src, b.Attr.Params)
	if err != nil {
		return nil, err
	}
	rp, err := bind.MatrixRuler(src)
	if err != nil {
		return nil, err
	}
	for _, p := range []bind.Package{bind.Item} {
		if err := b.Err(p); err != nil {
			return nil, err
		}
	}
	e := &CombatEnv{Bundle: b, Kit: kit, Matrix: mp, Ruler: rp}
	e.Gaps = append(e.Gaps, mgaps...)
	e.Gaps = append(e.Gaps,
		"标尺构筑按 23§6 的面板倍率装配（裸装＋装备份额×装备系数）：G2、G3 的标尺词条、套装与标准魂没有装配（兽魂神通数值分量没有配置字段；标尺词条与套装件位没有配置表），G 档比值与对局时长不含这三项",
		"G0 没有标尺（23§6），按 band_attribute_range 的 G0 下限装配（ISS-118）",
		"多目标命中不模拟站位：范围技能按 max_targets 命中（为空时命中全部敌人），群体格的敌人都算在范围内（DEC-2026-089）；群体治疗只治疗自身",
		"技能表没有位移字段（ISS-105），位移与机动指标为 0",
		"对局只有近身开局：远距离开局距离没有出处（ISS-118），且内核不模拟移动",
	)
	for _, g := range kgaps {
		e.Gaps = append(e.Gaps, "时间轴未表达 "+g)
	}
	return e, nil
}

// realmOf returns the realm of a node.
func (e *CombatEnv) realmOf(node build.Node) (build.RealmID, error) {
	a, err := realm.Anchors(e.Bundle.Realm.Params, node)
	return a.Realm, err
}

// bodyKit is the matrix.SourceKit of one ruler body: the bound bare body
// plus one equipment source that brings attack, HP and defense to the
// band's ruler (23 §6) or band end (04 §3.1).
type bodyKit struct {
	e     *CombatEnv
	node  build.Node
	class build.ClassID
	role  string
	band  build.Band
	end   matrix.BandEnd
}

func (k bodyKit) Anchors(n build.Node) (attr.NodeAnchors, error) {
	return realm.Anchors(k.e.Bundle.Realm.Params, n)
}

// Naked is the bare body plus the base crit and MP regeneration every
// character carries (05 §2.1: COMBAT-COMBAT-RULES-V1 crit, class
// resource_rules base regen).
func (k bodyKit) Naked(n build.Node, class build.ClassID) ([]attr.Source, error) {
	src, err := realm.NakedSources(k.e.Bundle.Realm.Params, n, class)
	if err != nil {
		return nil, err
	}
	base := func(id string, s attr.StatID, v int64) attr.Source {
		return attr.Source{ID: attr.SourceID(id), Stat: s, Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: v}
	}
	return append(src,
		base("base.crit", attr.StatCritChance, int64(k.e.Ruler.CritBase)),
		base("base.crit_mult", attr.StatCritMult, int64(k.e.Ruler.CritMult)),
		base("base.mp_regen", attr.StatMPRegen, int64(k.e.Bundle.Skill.Params.Mana.BaseRegen))), nil
}

// Equipment returns the ruler equipment of the kit's band and end.
func (k bodyKit) Equipment(build.EquipmentInstance) ([]attr.Source, error) {
	bare, target, err := k.e.bodyTargets(k.node, k.class, k.role, k.band, k.end)
	if err != nil {
		return nil, err
	}
	src := func(s attr.StatID, v int64) attr.Source {
		return attr.Source{ID: attr.SourceID("ruler." + string(s)), Stat: s, Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: v}
	}
	return []attr.Source{src(attr.StatAtkAverage, target[0]-bare[0]), src(attr.StatHPMax, target[1]-bare[1]), src(attr.StatDef, target[2]-bare[2])}, nil
}

func (k bodyKit) Sets([]build.EquipmentInstance) ([]attr.Source, []combat.Trigger, error) {
	return nil, nil, nil
}

func (k bodyKit) Soul(build.SoulInstance, attr.NodeAnchors) ([]attr.Source, skill.Contract, error) {
	return nil, skill.Contract{}, fmt.Errorf("sim: souls are not assembled (no ability value fields)")
}

func (k bodyKit) Skill(id build.SkillID) (skill.Contract, error) {
	for _, m := range k.e.Kit.Manuals {
		if c, ok := m.Skills[id]; ok {
			return c, nil
		}
	}
	return skill.Contract{}, fmt.Errorf("sim: unknown skill %s", id)
}

func (k bodyKit) Basic(class build.ClassID) (skill.Contract, error) {
	for _, m := range k.e.Kit.Manuals {
		if m.Class == class {
			return m.Basic, nil
		}
	}
	return skill.Contract{}, fmt.Errorf("sim: no basic attack for %s", class)
}

func (k bodyKit) Mechanics(m build.ManualID) (timeline.Mechanics, error) {
	r, err := k.e.realmOf(k.node)
	if err != nil {
		return timeline.Mechanics{}, err
	}
	return k.e.Kit.MechanicsAt(m, r)
}

// axes are the three panel axes of band_attribute_range.
var axes = [3]string{"ATK", "HP", "DEF"}

// bodyTargets returns the bare body and the target attack, HP and defense
// of a band and end: the ruler is bare + anchor × equipment share ×
// equipment coefficient (23 §6, 06 §4); G0 has no ruler and takes its band's
// lower bound; the attack end takes the role band's attack maximum and HP,
// defense minimum, the defense end the opposite (04 §3.1 item 1), and G2,
// G3 ends scale the G1 end by the band ruler over the G1 ruler.
func (e *CombatEnv) bodyTargets(node build.Node, class build.ClassID, role string, band build.Band, end matrix.BandEnd) (bare, target [3]int64, err error) {
	a, err := realm.Anchors(e.Bundle.Realm.Params, node)
	if err != nil {
		return bare, target, err
	}
	src, err := realm.NakedSources(e.Bundle.Realm.Params, node, class)
	if err != nil {
		return bare, target, err
	}
	for _, s := range src {
		switch s.Stat {
		case attr.StatAtkAverage:
			bare[0] = s.Raw
		case attr.StatHPMax:
			bare[1] = s.Raw
		case attr.StatDef:
			bare[2] = s.Raw
		}
	}
	anchor := [3]int64{a.Attack, a.HP, a.Defense}
	scaled := func(i int, r num.RatioFP) (int64, error) { return r.Apply(anchor[i], num.HalfUp) }
	if _, ok := e.Ruler.Equip[band]; !ok {
		for i, ax := range axes {
			lo, _, ok := e.Ruler.Range(band, role, ax)
			if !ok {
				return bare, target, fmt.Errorf("sim: band %s has neither a ruler nor an attribute range", band)
			}
			if target[i], err = scaled(i, lo); err != nil {
				return bare, target, err
			}
		}
		return bare, target, nil
	}
	mid := func(b build.Band) ([3]int64, error) {
		var out [3]int64
		share := e.Bundle.Item.Params.AxisShare
		shares := [3]num.BPS{share.Attack, share.HP, share.Defense}
		for i := range out {
			eq, err := shares[i].Apply(anchor[i], num.HalfUp)
			if err != nil {
				return out, err
			}
			v, err := e.Ruler.Equip[b][i].Apply(eq, num.HalfUp)
			if err != nil {
				return out, err
			}
			out[i] = bare[i] + v
		}
		return out, nil
	}
	m, err := mid(band)
	if err != nil || end == "" || end == endMid {
		return bare, m, err
	}
	g1, err := mid(bandG1)
	if err != nil {
		return bare, target, err
	}
	for i, ax := range axes {
		lo, hi, ok := e.Ruler.Range(bandG1, role, ax)
		if !ok {
			return bare, target, fmt.Errorf("sim: no G1 %s range for role %s", ax, role)
		}
		r := lo
		if (end == endAttack) == (i == 0) {
			r = hi
		}
		g1End, err := scaled(i, r)
		if err != nil {
			return bare, target, err
		}
		if target[i], err = num.MulDiv(g1End, m[i], g1[i], num.HalfUp); err != nil {
			return bare, target, err
		}
	}
	return bare, target, nil
}

// Band ends and the G1 band the ends are defined on (04 §3.1).
const (
	endAttack matrix.BandEnd = "ATTACK"
	endMid    matrix.BandEnd = "MID"
	bandG1    build.Band     = "G1"
)

// fighter assembles a manual's ruler body through matrix.Assemble.
func (e *CombatEnv) fighter(m build.ManualID, band build.Band, end matrix.BandEnd, id string, side int) (timeline.Combatant, error) {
	mk, ok := e.Kit.Manuals[m]
	if !ok {
		return timeline.Combatant{}, fmt.Errorf("sim: unknown manual %s", m)
	}
	lo := build.Loadout{Node: e.Ruler.Node, Class: mk.Class, Manual: m,
		Equipment: []build.EquipmentInstance{{Slot: "ruler"}}}
	for _, c := range mk.Bar {
		lo.SkillBar = append(lo.SkillBar, c.SkillID)
	}
	kit := bodyKit{e: e, node: e.Ruler.Node, class: mk.Class, role: mk.Role, band: band, end: end}
	return matrix.Assemble(e.Matrix, lo, kit, id, side)
}

// monsters returns n monsters of a tier at the matrix node on side 1.
func (e *CombatEnv) monsters(tier string, n int) ([]timeline.Combatant, error) {
	a, err := realm.Anchors(e.Bundle.Realm.Params, e.Ruler.Node)
	if err != nil {
		return nil, err
	}
	var out []timeline.Combatant
	for i := 1; i <= n; i++ {
		c, err := matrix.MonsterCombatant(e.Matrix, tier, a, fmt.Sprintf("m%d", i), 1)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

// scenario is a run setup under the snapshot's identity.
func (e *CombatEnv) scenario(kind timeline.ScenarioKind, scene combat.SceneType, limit num.Millis, targets int, seed uint64) timeline.Scenario {
	return timeline.Scenario{Kind: kind, Scene: scene, TimeLimit: limit, Seed: seed, TargetCount: targets,
		RuleVersion: ruleVersion, ConfigHash: e.Bundle.ConfigHash}
}

// ruleVersion names the simulation rules in replay IDs.
const ruleVersion = "shj-sim-p0"

// runSeed derives the scenario seed of run i of a cell from the command
// seed through the platform random source (deterministic).
func runSeed(seed uint64, cell string, i int) uint64 {
	return rng.NewCombat(seed, uint64(i), "shj-sim/"+cell).Uint64()
}

// CombatOptions are the run counts of a combat command.
type CombatOptions struct {
	Seed    uint64
	Seeds   int // runs per cell
	Workers int // parallel workers; 0 = number of CPUs
	// Progress, when set, is told how many of the top-level jobs are done.
	Progress func(done, total int)
}

func (o CombatOptions) workers() int {
	if o.Workers > 0 {
		return o.Workers
	}
	return runtime.NumCPU()
}

// parallel runs fn(0..n-1) on the option's workers; results are indexed, so
// the output does not depend on scheduling. The first error is returned.
func parallel[T any](o CombatOptions, n int, fn func(i int) (T, error)) ([]T, error) {
	out := make([]T, n)
	errs := make([]error, n)
	jobs := make(chan int)
	var wg sync.WaitGroup
	var done atomic.Int64
	for range min(o.workers(), max(n, 1)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				out[i], errs[i] = fn(i)
				if o.Progress != nil {
					o.Progress(int(done.Add(1)), n)
				}
			}
		}()
	}
	for i := range n {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}
