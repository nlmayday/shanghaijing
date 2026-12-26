package sim

import (
	"fmt"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Loadouts of the kill-time regression.
const (
	loadNaked   = "naked"       // bare body, no equipment
	loadStarter = "starter"     // bare body + the QR-E starter weapon (ISS-305①)
	loadG1      = "g1_standard" // G1 ruler body (23 §6), strict, no souls or sets
	kindTTK     = "ttk"
)

var ttkLoadouts = []string{loadNaked, loadStarter, loadG1}

// ttkCell is one node × tier × loadout × class.
type ttkCell struct {
	Node build.Node
	// MonsterNode is the monster's strength node; 0 = the player's node.
	MonsterNode build.Node
	Tier        string
	Loadout     string
	Class       ttkClass
}

// TTK is shj-sim ttk (ISS-305①): the kill time of one normal monster at the
// player's node (02_requirements/10 §2.1) for every node of the starter
// weapon's realm × normal tier × naked / starter weapon / G1 standard,
// each class on its first manual, with the skills unlocked at the node. The
// starter weapon at the starter node is judged against the 10 §2.1 target
// bands; the other rows are for reading.
func TTK(e *CombatEnv, o CombatOptions) (Report, error) {
	if e.ttkErr != nil {
		return Report{}, e.ttkErr
	}
	start := e.ttk.start()
	var cells []ttkCell
	for _, n := range starterNodes(e.Bundle.Item.Params, start) {
		for _, tier := range e.ttk.normalTiers() {
			for _, c := range e.ttk.Classes {
				for _, l := range ttkLoadouts {
					cells = append(cells, ttkCell{Node: n, Tier: tier, Loadout: l, Class: c})
				}
			}
		}
	}
	stats, err := parallel(o, len(cells), func(i int) ([4]num.Millis, error) { return e.ttkCell(cells[i], o) })
	if err != nil {
		return Report{}, err
	}
	r := Report{Command: "ttk", Notes: []string{coverage(fmt.Sprintf("起始节点 %d 所在境界各节点 × 普通怪三层级 × 裸装、出生武器、G1 标尺 × 四门派首功法，每格 %d 个种子", start, max(o.Seeds, 1)),
		"单怪、同节点（10§2.1）；技能栏只放该节点已解锁的技能，槽数按节点解锁；G1 标尺不装兽魂与套装（04§9.1 口径）",
		"判定只看出生武器在起始节点的 P50，目标区间取 COMBAT-MATRIX-V1 ttk.*（10§2.1）",
		"实际怪物一节：启用的野外怪（普通、稀有、精英，教学与开发怪除外）按世界出生节点（刷新池 spawn_node，没写取 node_lo）生成，对所在区域 node_lo–node_hi 各节点的 G1 标尺，只报告不阻塞（总指挥 2026-12-26）")}}
	s := Section{Title: "普通怪击杀时长（10§2.1，ISS-305①）", Columns: []string{"node", "tier", "class", "manual", "loadout",
		"ttk_p50_s", "ttk_p90_s", "timeouts", "target_s", "verdict"}}
	for i, c := range cells {
		st, t := stats[i], e.ttk.Targets[c.Tier]
		verdict := "-"
		if c.Loadout == loadStarter && c.Node == start {
			verdict = "PASS"
			if st[0] < t[0] || st[0] > t[1] {
				verdict = "OUTSIDE_TARGET"
				r.Review = append(r.Review, fmt.Sprintf("%s 出生武器节点 %d 击杀%s P50 %s 秒，目标 %s–%s 秒（10§2.1）",
					c.Class.Class, c.Node, c.Tier, s2(st[0]), s2(t[0]), s2(t[1])))
			}
		}
		s.Rows = append(s.Rows, []string{strconv.Itoa(int(c.Node)), c.Tier, string(c.Class.Class), string(c.Class.Manual),
			c.Loadout, s2(st[0]), s2(st[1]), strconv.Itoa(int(st[2])), s2(t[0]) + "–" + s2(t[1]), verdict})
	}
	ms, review, err := e.ttkMonsterSection(o)
	if err != nil {
		return Report{}, err
	}
	r.Review = append(r.Review, review...)
	r.Sections = []Section{s, ms}
	return r, nil
}

func s2(ms num.Millis) string {
	return strconv.FormatFloat(float64(ms)/num.MillisPerSecond, 'f', 2, 64)
}

// start is the starter weapon's node (the same for every class).
func (p ttkParams) start() build.Node {
	for _, c := range p.Classes {
		return p.Kits[c.Class].Gen.Node
	}
	return 0
}

// ttkCell runs one cell's seeds: P50 and P90 kill time and the number of
// runs that hit the time limit.
func (e *CombatEnv) ttkCell(c ttkCell, o CombatOptions) ([4]num.Millis, error) {
	var out [4]num.Millis
	key := fmt.Sprintf("%d/%s/%s/%s", c.Node, c.Tier, c.Class.Class, c.Loadout)
	if c.MonsterNode != 0 {
		key += fmt.Sprintf("/m%d", c.MonsterNode)
	}
	var ds []num.Millis
	for i := range max(o.Seeds, 1) {
		cs, err := e.ttkCombatants(c)
		if err != nil {
			return out, fmt.Errorf("sim: ttk %s: %w", key, err)
		}
		sc := e.scenario(kindTTK, combat.ScenePVE, e.Matrix.Cells.PVELimit, 1, runSeed(o.Seed, "ttk/"+key, i))
		res, err := timeline.Run(e.Kit.Params, sc, cs)
		if err != nil {
			return out, fmt.Errorf("sim: ttk %s: %w", key, err)
		}
		if res.EndReason != timeline.EndKill {
			out[2]++
		}
		ds = append(ds, res.Duration)
	}
	sorted := sortedCopy(ds)
	out[0], out[1] = nearestRank(sorted, 0.5), nearestRank(sorted, 0.9)
	return out, nil
}

// ttkCombatants assembles the cell's player and one monster of the tier at
// the same node.
func (e *CombatEnv) ttkCombatants(c ttkCell) ([]timeline.Combatant, error) {
	mk, ok := e.Kit.Manuals[c.Class.Manual]
	if !ok {
		return nil, fmt.Errorf("unknown manual %s", c.Class.Manual)
	}
	lo := build.Loadout{Node: c.Node, Class: c.Class.Class, Manual: c.Class.Manual}
	slots := 0
	for _, n := range e.Bundle.Skill.Params.SlotUnlockNodes {
		if n <= c.Node {
			slots++
		}
	}
	for _, s := range mk.Bar {
		if s.UnlockNode <= c.Node && len(lo.SkillBar) < slots {
			lo.SkillBar = append(lo.SkillBar, s.SkillID)
		}
	}
	switch c.Loadout {
	case loadStarter:
		w, err := e.starterWeapon(c.Class.Class)
		if err != nil {
			return nil, err
		}
		lo.Equipment = []build.EquipmentInstance{w}
	case loadG1:
		lo.Equipment = []build.EquipmentInstance{{Slot: rulerSlot}}
	}
	kit := ttkKit{bodyKit{e: e, node: c.Node, class: c.Class.Class, role: mk.Role, band: bandG1, end: endMid}}
	a, err := matrix.Assemble(e.Matrix, lo, kit, "a", 0)
	if err != nil {
		return nil, err
	}
	mnode := c.Node
	if c.MonsterNode != 0 {
		mnode = c.MonsterNode
	}
	anchors, err := kit.Anchors(mnode)
	if err != nil {
		return nil, err
	}
	m, err := matrix.MonsterCombatant(e.Matrix, c.Tier, anchors, "m1", 1)
	return []timeline.Combatant{a, m}, err
}

// starterWeapon is the class's QR-E weapon generated by the formula
// library exactly as the grant does (item.GenerateTutorial), on a fixed
// generation event.
func (e *CombatEnv) starterWeapon(class build.ClassID) (build.EquipmentInstance, error) {
	k := e.ttk.Kits[class]
	res, err := item.GenerateTutorial(e.Bundle.Item.Params, item.TutorialRequest{GenEventID: 1, Template: k.Template,
		Node: k.Gen.Node, Grade: k.Gen.Grade, Aptitude: k.Gen.Aptitude, AffixCount: k.Gen.AffixCount, AffixTier: k.Gen.AffixTier,
		Qualified: k.Qualified, Entitlement: k.Bundle}, contract.PlatformStreams{})
	return res.Instance, err
}

// ttkKit is the body kit with real equipment instances: a generated piece
// brings its base, enhancement and affix sources (item.InstanceSources).
type ttkKit struct{ bodyKit }

func (k ttkKit) Equipment(inst build.EquipmentInstance) ([]attr.Source, error) {
	if inst.TemplateID == "" {
		return k.bodyKit.Equipment(inst)
	}
	return item.InstanceSources(k.e.Bundle.Item.Params, inst, 0)
}
