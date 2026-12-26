package sim

import (
	"strconv"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// ISS-305①: the normal-tier kill-time regression (02_requirements/10 §2.1)
// covers every node of the starter weapon's realm × the three normal tiers
// × naked / starter weapon / G1 standard, for each class's first manual.
// The band is judged against the standard build of the node (G1 ruler): at
// the starter node every class kills each normal tier within its 10 §2.1
// target band. The starter weapon is below standard gear, so since the
// normal-monster HP x1.5 ruling (ISS-350, controller 2026-12-26) it may run
// above the band's upper limit at node 1, never below its floor; the weapon
// never makes a kill slower than naked.
func TestTTKStarterBands(t *testing.T) {
	e := formalCombat(t)
	r, err := TTK(e, CombatOptions{Seed: 1, Seeds: 20})
	if err != nil {
		t.Fatal(err)
	}
	s := section(t, r, "普通怪击杀时长")
	node, tier, load, class := col(t, s, "node"), col(t, s, "tier"), col(t, s, "loadout"), col(t, s, "class")
	p50, target := col(t, s, "ttk_p50_s"), col(t, s, "target_s")
	if len(s.Rows) != 4*3*3*4 {
		t.Fatalf("%d rows, want 144", len(s.Rows))
	}
	naked := map[string]float64{}
	for _, row := range s.Rows {
		v, err := strconv.ParseFloat(row[p50], 64)
		if err != nil {
			t.Fatalf("row %v: p50 %q", row, row[p50])
		}
		key := row[node] + row[tier] + row[class]
		lo, hi := bandOf(t, row[target])
		switch row[load] {
		case loadNaked:
			naked[key] = v
		case loadG1:
			if row[node] == "1" && (v < lo || v > hi) {
				t.Errorf("G1 standard node 1 %s %s: %ss, target %s s", row[class], row[tier], row[p50], row[target])
			}
		case loadStarter:
			if row[node] == "1" && v < lo {
				t.Errorf("starter weapon node 1 %s %s: %ss below target %s s", row[class], row[tier], row[p50], row[target])
			}
			if n, ok := naked[key]; ok && v > n {
				t.Errorf("%s: starter weapon %ss slower than naked %ss", key, row[p50], strconv.FormatFloat(n, 'f', 2, 64))
			}
		}
	}
}

// 总指挥 2026-12-26（TTK 低于 2 秒排查）：10 §2 的判定口径是同节点标准
// 构筑。shj-sim ttk 另有一节：每只启用的野外怪（普通三层级、稀有、精英；
// 教学与开发怪除外）按世界的出生节点生成：每个刷新池的 spawn_node，没写
// 就是模板 node_lo（world/spawn 与本节共用 bind.SpawnNodesOf）；不在任何
// 刷新池里的怪按 node_lo、池列 "-"。对它所在区域 node_lo–node_hi 每个节点
// 的 G1 标尺 × 四门派首功法；目标取 10 §2.1（稀有 10–25 秒、精英 20–45
// 秒）。判定只报告、不阻塞。
func TestTTKMonsterG1Report(t *testing.T) {
	src := formalSnapshot(t)
	e := formalCombat(t)
	r, err := TTK(e, CombatOptions{Seed: 1, Seeds: 3})
	if err != nil {
		t.Fatal(err)
	}
	s := section(t, r, "实际怪物击杀时长")
	mon, rank, mnode, pnode := col(t, s, "monster"), col(t, s, "rank"), col(t, s, "monster_node"), col(t, s, "player_node")
	group := col(t, s, "spawn_groups")
	load, hp, def, target, verdict := col(t, s, "loadout"), col(t, s, "hp"), col(t, s, "def"), col(t, s, "target_s"), col(t, s, "verdict")
	_ = col(t, s, "ttk_p50_s")
	lo := map[string]build.Node{}
	for _, row := range src.ActiveRows("monster/monster_templates") {
		n, _ := row["node_lo"].(int64)
		lo[str(row["id"])] = build.Node(n)
	}
	seen := map[string]int{}
	nodes := map[string]map[string]bool{}
	for _, row := range s.Rows {
		seen[row[mon]]++
		if nodes[row[mon]] == nil {
			nodes[row[mon]] = map[string]bool{}
		}
		nodes[row[mon]][row[mnode]] = true
		if row[load] != loadG1 {
			t.Errorf("row %v: loadout %s, want %s", row, row[load], loadG1)
		}
		switch row[verdict] {
		case "PASS", "BELOW_TARGET", "ABOVE_TARGET":
		default:
			t.Errorf("row %v: verdict %q", row, row[verdict])
		}
		if row[mon] == "m104" && (row[rank] != "ELITE" || row[target] != "20.00–45.00") {
			t.Errorf("m104 row %v: want ELITE, target 20–45 s", row)
		}
		if row[mon] == "m106" && row[target] != "10.00–25.00" {
			t.Errorf("m106 row %v: want target 10–25 s", row)
		}
		want := map[string]bool{}
		for _, at := range bind.SpawnNodesOf(src, row[mon], lo[row[mon]]) {
			if strconv.Itoa(int(at.Node)) == row[mnode] {
				want[at.Group] = true
			}
		}
		if len(want) == 0 && (row[group] != "-" || row[mnode] != strconv.Itoa(int(lo[row[mon]]))) {
			t.Errorf("row %v: monster node is no spawn node of the monster's pools (or node_lo with pool \"-\")", row)
		}
		for _, g := range strings.Split(row[group], "+") {
			if len(want) > 0 && !want[g] {
				t.Errorf("row %v: pool %s does not spawn it at node %s", row, g, row[mnode])
			}
		}
		_, err1 := strconv.Atoi(row[mnode])
		_, err2 := strconv.Atoi(row[pnode])
		if err1 != nil || err2 != nil || row[hp] == "" || row[def] == "" {
			t.Errorf("row %v: hp/def empty or nodes unparsed", row)
		}
	}
	// m101–m106 and the w02 monsters: each spawn node × player nodes lo–hi
	// (4 nodes) × 4 classes; tutorial and dev monsters are not field
	// monsters; region bosses have no 10 §2.1 solo band.
	for _, id := range []string{"m101", "m102", "m103", "m104", "m105", "m106", "m201", "m203", "m206"} {
		if len(nodes[id]) == 0 || seen[id] != 4*4*len(nodes[id]) {
			t.Errorf("%s: %d rows over %d spawn nodes, want 16 each", id, seen[id], len(nodes[id]))
		}
	}
	for _, id := range []string{"m101_tut", "m_dev_brute", "m108"} {
		if seen[id] != 0 {
			t.Errorf("%s: %d rows, want none", id, seen[id])
		}
	}
}

// bandOf parses a target_s cell "lo–hi" in seconds.
func bandOf(t *testing.T, cell string) (float64, float64) {
	t.Helper()
	lo, hi, ok := strings.Cut(cell, "–")
	a, errA := strconv.ParseFloat(lo, 64)
	b, errB := strconv.ParseFloat(hi, 64)
	if !ok || errA != nil || errB != nil {
		t.Fatalf("target %q", cell)
	}
	return a, b
}
