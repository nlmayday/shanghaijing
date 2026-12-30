package formal

import (
	"path/filepath"
	"slices"
	"testing"
)

// P2-D02: growth and account base configuration. Expected values are the design
// tables named in each comment; nothing here is read back from the config itself.

// 06§9 "节点解锁" rows of nodes 1-8 combined with 04§2.2 "解锁节点" (the skill
// rows). The non-skill ids are the closed vocabulary of
// data/schema/_common/check_targets.yaml (unlock_ids, P2-S02).
//
//	node 1: 第1主动槽, 地图进入（地图、普通野外）, 背包与角色仓库（06§9 炼气初期 行）, A0、A1
//	node 2: 第2主动槽, NPC商店（ISS-385：地图、NPC商店有配置对象，P2 补进清单）, A2
//	node 3: 第3主动槽, 功法试修（两条功法的浅层主动）, A3
//	node 5: 两条功法的终式
//
// Other unlock kinds of 06§9 (组队, 本命兽魂试用, 市场, 洞天, 构筑, 重铸, 悬赏 ...) have
// no config object yet; ISS-385 lists the later task that adds each to the vocabulary.
var p2d02ExtraUnlocks = map[int64][]string{
	1: {"slot.active_1", "map.enter", "capacity.bag", "capacity.character_warehouse"},
	2: {"slot.active_2", "shop.npc"},
	3: {"slot.active_3", "manual.trial"},
	5: {"manual.finisher"},
}

func TestP2D02RealmNodeUnlocksMatchDesign(t *testing.T) {
	classes := table(t, "class/classes")
	manuals := byKey(t, table(t, "skill/manuals"), "id")

	want := map[int64][]string{}
	for n, ids := range p2d02ExtraUnlocks {
		want[n] = append(want[n], ids...)
	}
	for _, c := range classes {
		active := strs(c["active_skill_ids"])
		if len(active) != 8 {
			t.Fatalf("%s: %d active skills, want 8 (04§2.1)", str(c["class_id"]), len(active))
		}
		// 04§2.2: A0 and A1 at node 1, A2 at node 2, A3 at node 3.
		for i, node := range []int64{1, 1, 2, 3} {
			want[node] = append(want[node], active[i])
		}
		for _, mid := range strs(c["manual_ids"]) {
			m, ok := manuals[mid]
			if !ok {
				t.Fatalf("manual %s missing", mid)
			}
			// 04§2.2: shallow skills at node 3, finishers at node 5.
			want[3] = append(want[3], str(m["shallow_skill_id"]))
			want[5] = append(want[5], str(m["finisher_skill_id"]))
		}
	}

	for _, r := range table(t, "realm/realm_nodes") {
		n := ival(t, r["node_id"])
		if n > 8 {
			continue
		}
		got := strs(r["unlock_ids"])
		exp := slices.Clone(want[n])
		slices.Sort(got)
		slices.Sort(exp)
		if !slices.Equal(got, exp) {
			t.Errorf("node %d unlock_ids\n got  %v\n want %v (06§9, 04§2.2)", n, got, exp)
		}
	}
}

// ISS-385 (总指挥 2026-12-29): P2 adds only the unlock kinds that have a
// config object (map entry, NPC shop); every other 06§9 kind (组队, 本命兽魂试用,
// 市场, 洞天, 构筑, 重铸, 悬赏 ...) joins the vocabulary with the task that builds
// it, so the vocabulary is exactly the kinds the nodes above use.
func TestP2D02UnlockVocabularyHasNoFutureKinds(t *testing.T) {
	vocab := strs(obj(readYAML(t, filepath.Join(repoData, "schema", "_common", "check_targets.yaml")))["unlock_ids"])
	var want []string
	for _, ids := range p2d02ExtraUnlocks {
		want = append(want, ids...)
	}
	slices.Sort(vocab)
	slices.Sort(want)
	if !slices.Equal(vocab, want) {
		t.Errorf("check_targets unlock_ids\n got  %v\n want %v (ISS-385: only kinds with a config object in P2)", vocab, want)
	}
}

// 15§6.1, 15§7 and 06§9 (DEC-2026-024): the capacity numbers.
func TestP2D02InventoryCapacityMatchesDesign(t *testing.T) {
	rows := table(t, "account/inventory_rules")
	if len(rows) != 1 {
		t.Fatalf("%d inventory_rules rows, want 1", len(rows))
	}
	r := rows[0]

	// breakthrough nodes = first node of 筑基、金丹、元婴 (06§9 "筑基/金丹/元婴初期").
	var breakthrough []int64
	for _, n := range table(t, "realm/realm_nodes") {
		if ival(t, n["stage_index"]) != 1 {
			continue
		}
		switch str(n["realm_id"]) {
		case "zhuji", "jindan", "yuanying":
			breakthrough = append(breakthrough, ival(t, n["node_id"]))
		}
	}
	slices.Sort(breakthrough)
	if !slices.Equal(breakthrough, []int64{5, 9, 13}) {
		t.Fatalf("breakthrough nodes derived from realm_nodes %v, want [5 9 13]", breakthrough)
	}

	for _, c := range []struct {
		key, name                             string
		base, bonus, freeMax, paid, paidTotal int64
	}{
		// 15§6.1: base 60, +10 per breakthrough to 90, paid up to +30, total cap 120.
		{"bag", "bag", 60, 10, 90, 30, 120},
		// 15§7: base 120, +20 per breakthrough to 180, paid up to +60, total cap 240.
		{"character_warehouse", "character warehouse", 120, 20, 180, 60, 240},
	} {
		o := obj(r[c.key])
		if got := paramNum(t, o["base_slots_ref"]); got != c.base {
			t.Errorf("%s base %d, want %d", c.name, got, c.base)
		}
		if got := paramNum(t, o["breakthrough_bonus_slots_ref"]); got != c.bonus {
			t.Errorf("%s breakthrough bonus %d, want %d", c.name, got, c.bonus)
		}
		var nodes []int64
		for _, v := range list(param(t, o["breakthrough_nodes_ref"])) {
			nodes = append(nodes, ival(t, v))
		}
		if !slices.Equal(nodes, breakthrough) {
			t.Errorf("%s bonus nodes %v, want %v", c.name, nodes, breakthrough)
		}
		free := paramNum(t, o["free_max_ref"])
		if free != c.freeMax || free != c.base+c.bonus*int64(len(nodes)) {
			t.Errorf("%s free max %d, want %d (= base + bonus x nodes)", c.name, free, c.freeMax)
		}
		paid := paramNum(t, o["paid_extension_ref"])
		if paid != c.paid || free+paid != c.paidTotal {
			t.Errorf("%s paid extension %d (total %d), want %d (total %d); paid stacks on top of free", c.name, paid, free+paid, c.paid, c.paidTotal)
		}
	}
	// 15§7: account warehouse base 40, paid up to 80.
	aw := obj(r["account_warehouse"])
	base, paid := paramNum(t, aw["base_slots_ref"]), paramNum(t, aw["paid_extension_ref"])
	if base != 40 || base+paid != 80 {
		t.Errorf("account warehouse base %d paid %d, want 40 and total 80", base, paid)
	}
	// 15§7 / 11§2: achievements grant no capacity.
	if v, ok := r["achievement_grants_capacity"].(bool); !ok || v {
		t.Errorf("achievement_grants_capacity = %#v, want false", r["achievement_grants_capacity"])
	}
}

// 06§11: manual switching costs 15 minutes of the node's standard normal
// farming (00§3: 600r spirit stone per hour), cools down 30 minutes, and is free
// for the first trial and the first switch after each breakthrough.
func TestP2D02ManualSwitchRuleMatchesDesign(t *testing.T) {
	manuals := table(t, "skill/manuals")
	if len(manuals) != 8 {
		t.Fatalf("%d manuals, want 8", len(manuals))
	}
	for _, m := range manuals {
		id := str(m["manual_id"])
		sr := obj(m["switch_rule"])
		pre := obj(sr["precondition"])
		if pre["safe_zone"] != true || pre["out_of_combat"] != true {
			t.Errorf("%s: precondition %v, want safe zone and out of combat (06§11)", id, pre)
		}
		if got := paramNum(t, sr["cost_ref"]); got != 15 {
			t.Errorf("%s: switch cost %d minutes, want 15 (06§11)", id, got)
		}
		if got := paramNum(t, sr["cooldown_ms_ref"]); got != 30*60*1000 {
			t.Errorf("%s: switch cooldown %d ms, want 1800000 (06§11)", id, got)
		}
		free := strs(sr["free_on"])
		slices.Sort(free)
		if !slices.Equal(free, []string{"FIRST_AFTER_BREAKTHROUGH", "FIRST_TRIAL"}) {
			t.Errorf("%s: free_on %v, want first trial and first after breakthrough (06§11)", id, free)
		}
	}
	if got := paramNum(t, "param:SKILL-MANUALS-V1/switch_rule.std_stone_per_hour"); got != 600 {
		t.Errorf("std_stone_per_hour %d, want 600 (00§3 普通怪 600r)", got)
	}
}

// 11§2, 11§14: 灵石 and 玄玉 are separate and never converted; all amounts are
// 64-bit integers.
func TestP2D02CurrenciesNotConvertibleAndInt64(t *testing.T) {
	rows := byKey(t, table(t, "eco/currencies"), "currency_id")
	for _, id := range []string{"SPIRIT_STONE", "XUAN_JADE", "GUILD_CONTRIBUTION", "RANGER_REPUTATION", "SOUL_ESSENCE"} {
		if _, ok := rows[id]; !ok {
			t.Errorf("currency %s missing (11§2)", id)
		}
	}
	if len(rows) != 5 {
		t.Errorf("%d currencies, want 5 (11§2: no new permanent currencies)", len(rows))
	}
	for id, r := range rows {
		if str(r["amount_type"]) != "INT64" {
			t.Errorf("%s: amount_type %s, want INT64 (11§14)", id, str(r["amount_type"]))
		}
		if c := list(r["convertible_to"]); len(c) != 0 {
			t.Errorf("%s: convertible_to %v, want empty (11§2)", id, c)
		}
	}
	stone, jade := rows["SPIRIT_STONE"], rows["XUAN_JADE"]
	if stone["tradable"] != true || str(stone["scope"]) != "CHARACTER" {
		t.Errorf("spirit stone: tradable %v scope %s, want tradable character currency (11§2)", stone["tradable"], str(stone["scope"]))
	}
	if jade["tradable"] != false || str(jade["scope"]) != "ACCOUNT" {
		t.Errorf("xuan jade: tradable %v scope %s, want untradable account wallet (11§2)", jade["tradable"], str(jade["scope"]))
	}
	if got := strs(jade["sources"]); !slices.Equal(got, []string{"PAYMENT"}) {
		t.Errorf("xuan jade sources %v, want payment only (11§2: not dropped, not converted)", got)
	}
	if slices.Contains(strs(stone["sources"]), "PAYMENT") {
		t.Errorf("spirit stone has a PAYMENT source (11§2)")
	}
}
