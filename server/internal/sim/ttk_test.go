package sim

import (
	"strconv"
	"testing"
)

// ISS-305①: the normal-tier kill-time regression (02_requirements/10 §2.1)
// covers every node of the starter weapon's realm × the three normal tiers
// × naked / starter weapon / G1 standard, for each class's first manual.
// With the starter weapon at the starter node every class kills each normal
// tier within its 10 §2.1 target band; the weapon never makes a kill slower.
func TestTTKStarterBands(t *testing.T) {
	e := formalCombat(t)
	r, err := TTK(e, CombatOptions{Seed: 1, Seeds: 20})
	if err != nil {
		t.Fatal(err)
	}
	s := section(t, r, "普通怪击杀时长")
	node, tier, load, class := col(t, s, "node"), col(t, s, "tier"), col(t, s, "loadout"), col(t, s, "class")
	p50, verdict := col(t, s, "ttk_p50_s"), col(t, s, "verdict")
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
		switch row[load] {
		case loadNaked:
			naked[key] = v
		case loadStarter:
			if row[node] == "1" && row[verdict] != "PASS" {
				t.Errorf("starter weapon node 1 %s %s: %ss (%s)", row[class], row[tier], row[p50], row[verdict])
			}
			if n, ok := naked[key]; ok && v > n {
				t.Errorf("%s: starter weapon %ss slower than naked %ss", key, row[p50], strconv.FormatFloat(n, 'f', 2, 64))
			}
		}
	}
}

// 总指挥 2026-12-26（TTK 低于 2 秒排查）：10 §2 的判定口径是同节点标准
// 构筑。shj-sim ttk 另有一节：每只启用的野外怪（普通三层级、稀有、精英；
// 教学与开发怪除外）按世界的出生节点 node_lo 生成（world/spawn），对它所在
// 区域 node_lo–node_hi 每个节点的 G1 标尺 × 四门派首功法；目标取 10 §2.1
// （稀有 10–25 秒、精英 20–45 秒）。判定只报告、不阻塞。
func TestTTKMonsterG1Report(t *testing.T) {
	e := formalCombat(t)
	r, err := TTK(e, CombatOptions{Seed: 1, Seeds: 3})
	if err != nil {
		t.Fatal(err)
	}
	s := section(t, r, "实际怪物击杀时长")
	mon, rank, mnode, pnode := col(t, s, "monster"), col(t, s, "rank"), col(t, s, "monster_node"), col(t, s, "player_node")
	load, hp, def, target, verdict := col(t, s, "loadout"), col(t, s, "hp"), col(t, s, "def"), col(t, s, "target_s"), col(t, s, "verdict")
	_ = col(t, s, "ttk_p50_s")
	seen := map[string]int{}
	for _, row := range s.Rows {
		seen[row[mon]]++
		if row[load] != loadG1 {
			t.Errorf("row %v: loadout %s, want %s", row, row[load], loadG1)
		}
		switch row[verdict] {
		case "PASS", "BELOW_TARGET", "ABOVE_TARGET":
		default:
			t.Errorf("row %v: verdict %q", row, row[verdict])
		}
		if row[mon] == "m104" && (row[rank] != "ELITE" || row[mnode] != "1" || row[target] != "20.00–45.00") {
			t.Errorf("m104 row %v: want ELITE at node 1, target 20–45 s", row)
		}
		if row[mon] == "m106" && row[target] != "10.00–25.00" {
			t.Errorf("m106 row %v: want target 10–25 s", row)
		}
		mn, err1 := strconv.Atoi(row[mnode])
		pn, err2 := strconv.Atoi(row[pnode])
		if err1 != nil || err2 != nil || pn < mn || row[hp] == "" || row[def] == "" {
			t.Errorf("row %v: hp/def empty or player node below monster node", row)
		}
	}
	// m101–m106 and the w02 monsters at player nodes lo–hi (4 nodes) × 4
	// classes; tutorial and dev monsters are not field monsters; region
	// bosses have no 10 §2.1 solo band.
	for _, id := range []string{"m101", "m102", "m103", "m104", "m105", "m106", "m201", "m203", "m206"} {
		if seen[id] != 4*4 {
			t.Errorf("%s: %d rows, want 16", id, seen[id])
		}
	}
	for _, id := range []string{"m101_tut", "m_dev_brute", "m108"} {
		if seen[id] != 0 {
			t.Errorf("%s: %d rows, want none", id, seen[id])
		}
	}
}
