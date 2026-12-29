package sim

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Monster rows the field-monster section leaves out: the tutorial fox
// (ISS-330) and the dev training brute are not field monsters.
var ttkSkipTags = []string{"tutorial_only", "dev_only"}

const (
	ttkMonsterTable = "monster/monster_templates"
	ttkNormalPrefix = "NORMAL_"
)

// ttkMonster is one active field monster template at one of its spawn
// nodes: its rank, the node range of its region, the node the world spawns
// it at and the pools that spawn it there ("-" for a monster in no pool,
// born at node_lo). World and simulation resolve the node alike
// (bind.SpawnNodesOf: the pool's spawn_node, else node_lo).
type ttkMonster struct {
	ID     string
	Rank   string
	Lo, Hi build.Node
	Spawn  build.Node
	Groups string
	// Skills are the template's skill_ids (ISS-375 pause period).
	Skills []string
}

// ttkNoGroup is the pool column of a monster in no spawn pool.
const ttkNoGroup = "-"

// bindTTKMonsters reads the active field monsters whose rank has a
// 10 §2.1 target, one entry per distinct spawn node, in ID then node order.
func bindTTKMonsters(src bind.Source, targets map[string][2]num.Millis) []ttkMonster {
	var out []ttkMonster
	for _, r := range src.ActiveRows(ttkMonsterTable) {
		rank := str(r["rank"])
		if _, ok := targets[rank]; !ok || hasAnyTag(r["tags"], ttkSkipTags) {
			continue
		}
		lo, _ := r["node_lo"].(int64)
		hi, _ := r["node_hi"].(int64)
		if lo <= 0 || hi < lo {
			continue
		}
		var skills []string
		for _, s := range list(r["skill_ids"]) {
			skills = append(skills, str(s))
		}
		out = append(out, spawnEntries(src, ttkMonster{ID: str(r["id"]), Rank: rank, Lo: build.Node(lo), Hi: build.Node(hi), Skills: skills})...)
	}
	slices.SortFunc(out, func(a, b ttkMonster) int {
		if c := strings.Compare(a.ID, b.ID); c != 0 {
			return c
		}
		return int(a.Spawn - b.Spawn)
	})
	return out
}

// spawnEntries splits a monster by the distinct nodes its pools spawn it
// at, pools at the same node joined with "+"; node_lo and "-" without a
// pool.
func spawnEntries(src bind.Source, m ttkMonster) []ttkMonster {
	ats := bind.SpawnNodesOf(src, m.ID, m.Lo)
	if len(ats) == 0 {
		m.Spawn, m.Groups = m.Lo, ttkNoGroup
		return []ttkMonster{m}
	}
	var out []ttkMonster
	byNode := map[build.Node]int{}
	for _, at := range ats {
		if i, ok := byNode[at.Node]; ok {
			out[i].Groups += "+" + at.Group
			continue
		}
		e := m
		e.Spawn, e.Groups = at.Node, at.Group
		byNode[at.Node] = len(out)
		out = append(out, e)
	}
	return out
}

func hasAnyTag(v any, tags []string) bool {
	for _, t := range list(v) {
		if slices.Contains(tags, str(t)) {
			return true
		}
	}
	return false
}

// normalTiers are the target tiers of the starter-weapon section.
func (p ttkParams) normalTiers() []string {
	var out []string
	for _, t := range p.Tiers {
		if strings.HasPrefix(t, ttkNormalPrefix) {
			out = append(out, t)
		}
	}
	return out
}

// ttkMonsterCell is one monster × player node × class with the G1 ruler at
// the player's node.
type ttkMonsterCell struct {
	Monster ttkMonster
	cell    ttkCell
}

// ttkMonsterSection is the field-monster kill-time report (总指挥
// 2026-12-26): every active field monster born at each of its spawn nodes,
// as the world spawns it (its pools' spawn_node, else node_lo), against the G1 ruler (23 §6, the standard build 10 §2 checks
// with) of every node of its region, each class's first manual. Report
// only: the verdict is read, never blocks.
func (e *CombatEnv) ttkMonsterSection(o CombatOptions) (Section, []string, error) {
	var cells []ttkMonsterCell
	for _, m := range e.ttk.Monsters {
		for n := m.Lo; n <= m.Hi; n++ {
			for _, c := range e.ttk.Classes {
				cells = append(cells, ttkMonsterCell{Monster: m,
					cell: ttkCell{Node: n, MonsterNode: m.Spawn, Tier: m.Rank, Loadout: loadG1, Class: c}})
			}
		}
	}
	stats, err := parallel(o, len(cells), func(i int) ([4]num.Millis, error) { return e.ttkCell(cells[i].cell, o) })
	if err != nil {
		return Section{}, nil, err
	}
	s := Section{Title: "实际怪物击杀时长：出生节点怪物 × 同区域各节点 G1 标尺（10§2、§2.1，只报告）",
		Columns: []string{"monster", "rank", "spawn_groups", "monster_node", "player_node", "class", "manual", "loadout", "hp", "def",
			"ttk_p50_s", "ttk_p90_s", "timeouts", "target_s", "verdict"}}
	counts := map[string]int{}
	for i, mc := range cells {
		c, st, t := mc.cell, stats[i], e.ttk.Targets[mc.cell.Tier]
		panel, err := e.ttkMonsterPanel(c)
		if err != nil {
			return Section{}, nil, err
		}
		verdict := ttkVerdict(st[0], t)
		counts[verdict]++
		s.Rows = append(s.Rows, []string{mc.Monster.ID, c.Tier, mc.Monster.Groups, strconv.Itoa(int(c.MonsterNode)), strconv.Itoa(int(c.Node)),
			string(c.Class.Class), string(c.Class.Manual), c.Loadout, i64(panel.HP), i64(panel.DEF),
			s2(st[0]), s2(st[1]), strconv.Itoa(int(st[2])), s2(t[0]) + "–" + s2(t[1]), verdict})
	}
	var review []string
	if n := counts["BELOW_TARGET"] + counts["ABOVE_TARGET"]; n > 0 {
		review = append(review, fmt.Sprintf("实际怪物 × 同区域节点 G1 标尺：%d 格 P50 低于目标、%d 格高于目标（共 %d 格，只报告；10§2.1）",
			counts["BELOW_TARGET"], counts["ABOVE_TARGET"], len(cells)))
	}
	return s, review, nil
}

// ttkVerdict judges a P50 against a target band.
func ttkVerdict(p50 num.Millis, t [2]num.Millis) string {
	switch {
	case p50 < t[0]:
		return "BELOW_TARGET"
	case p50 > t[1]:
		return "ABOVE_TARGET"
	}
	return "PASS"
}

// ttkMonsterPanel is the cell monster's 10 §2 panel at its node, the one
// the world builds (world/attrs through matrix.MonsterPanel).
func (e *CombatEnv) ttkMonsterPanel(c ttkCell) (matrix.MonsterStats, error) {
	kit := bodyKit{e: e, node: c.MonsterNode}
	a, err := kit.Anchors(c.MonsterNode)
	if err != nil {
		return matrix.MonsterStats{}, err
	}
	return matrix.MonsterPanel(e.Matrix, c.Tier, a)
}
