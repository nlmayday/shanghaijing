package formal

import (
	"fmt"
	"path/filepath"
	"regexp"
	"testing"
)

// P2-D03: stackable item templates (materials, consumables, quest items).
// Expected values are the tables of 02_requirements/24 §3 (supply goods, refine
// materials), 02_requirements/15 §6.1 (stack limits, quest container), 22 §1
// (refine materials) and 25 §3 (the MQ101 token); each want row names its source.

type itemWant struct {
	id        string
	category  string
	container string
	stack     int64
	bound     string
	tradable  bool
	sellable  bool
	tier      int64  // 0 = no realm tier
	use       string // use_kind, "" = none
	source    string
}

func p2d03Wants() []itemWant {
	w := []itemWant{
		// 24§3.2 refine materials of the two realms in this phase; 15§6.1 stack 999;
		// 22§1 unbound drops, 24§7.2 "可交易炼器材料" and "不以灵石收购".
		{"mat_ref_lq", "MATERIAL", "BAG", 999, "UNBOUND", true, false, 0, "", "24§3.2, 15§6.1, 24§7.2"},
		{"mat_ref_zj", "MATERIAL", "BAG", 999, "UNBOUND", true, false, 0, "", "24§3.2, 15§6.1, 24§7.2"},
		// 24§3.1 return talisman and help flare: bound on purchase, stack 20.
		{"item_return_talisman", "CONSUMABLE", "BAG", 20, "CHARACTER_ON_ACQUIRE", false, false, 0, "RETURN_CAMP", "24§3.1"},
		{"item_help_flare", "CONSUMABLE", "BAG", 20, "CHARACTER_ON_ACQUIRE", false, false, 0, "MARK_POSITION", "24§3.1"},
		// 15§6.1 quest items: quest container, stack 999; 25§3 MQ101 temporary token.
		{"item_xinglu_jade", "QUEST_ITEM", "QUEST", 999, "CHARACTER_ON_ACQUIRE", false, false, 0, "", "15§6.1, 25§3"},
	}
	for tier := int64(1); tier <= 5; tier++ {
		// 24§3.1 herbs: five realm tiers, bound on purchase, stack 99.
		w = append(w,
			itemWant{fmt.Sprintf("item_hp_potion_t%d", tier), "CONSUMABLE", "BAG", 99, "CHARACTER_ON_ACQUIRE", false, false, tier, "RECOVER_HP", "24§3.1"},
			itemWant{fmt.Sprintf("item_mp_potion_t%d", tier), "CONSUMABLE", "BAG", 99, "CHARACTER_ON_ACQUIRE", false, false, tier, "RECOVER_MP", "24§3.1"})
	}
	return w
}

func TestP2D03ItemTemplatesMatchDesign(t *testing.T) {
	rows := byKey(t, table(t, "item/item_templates"), "id")
	wants := p2d03Wants()
	if len(rows) != len(wants) {
		t.Errorf("%d item templates, want %d", len(rows), len(wants))
	}
	for _, w := range wants {
		r, ok := rows[w.id]
		if !ok {
			t.Errorf("item template %s missing (%s)", w.id, w.source)
			continue
		}
		if str(r["template_id"]) != w.id {
			t.Errorf("%s: template_id %q", w.id, str(r["template_id"]))
		}
		if str(r["category"]) != w.category || str(r["container"]) != w.container {
			t.Errorf("%s: category/container %s/%s, want %s/%s", w.id, str(r["category"]), str(r["container"]), w.category, w.container)
		}
		if got := ival(t, r["stack_limit_count"]); got != w.stack {
			t.Errorf("%s: stack limit %d, want %d (%s)", w.id, got, w.stack, w.source)
		}
		if str(r["bound_policy"]) != w.bound {
			t.Errorf("%s: bound policy %s, want %s (%s)", w.id, str(r["bound_policy"]), w.bound, w.source)
		}
		if got, _ := r["tradable"].(bool); got != w.tradable {
			t.Errorf("%s: tradable %v, want %v", w.id, got, w.tradable)
		}
		if got, _ := r["sellable_to_npc"].(bool); got != w.sellable {
			t.Errorf("%s: sellable_to_npc %v, want %v", w.id, got, w.sellable)
		}
		if w.tier != 0 {
			if got := ival(t, r["realm_tier"]); got != w.tier {
				t.Errorf("%s: realm tier %d, want %d", w.id, got, w.tier)
			}
		} else if _, has := r["realm_tier"]; has {
			t.Errorf("%s: unexpected realm tier", w.id)
		}
		if str(r["use_kind"]) != w.use {
			t.Errorf("%s: use kind %q, want %q", w.id, str(r["use_kind"]), w.use)
		}
		if str(r["display_name_key"]) != "loc.item."+w.id+".name" {
			t.Errorf("%s: display_name_key %q", w.id, str(r["display_name_key"]))
		}
	}
}

// 24§3.1: shared 30 s potion cooldown, 10 s return channel; herb effects are
// 3% / 4% of the maximum per second for 5 seconds (15% / 20%).
func TestP2D03ConsumableTimingAndEffects(t *testing.T) {
	rows := byKey(t, table(t, "item/item_templates"), "id")
	effects := byKey(t, table(t, "skill/effects"), "id")
	for _, w := range p2d03Wants() {
		if w.category != "CONSUMABLE" {
			continue
		}
		r := rows[w.id]
		if got := paramNum(t, r["cooldown_ms_ref"]); got != 30000 {
			t.Errorf("%s: cooldown %d ms, want 30000", w.id, got)
		}
		if w.use == "RETURN_CAMP" {
			if got := paramNum(t, r["channel_ms_ref"]); got != 10000 {
				t.Errorf("%s: channel %d ms, want 10000", w.id, got)
			}
		}
		if w.tier == 0 {
			continue
		}
		e, ok := effects[str(r["use_effect_id"])]
		if !ok {
			t.Errorf("%s: effect %q missing", w.id, str(r["use_effect_id"]))
			continue
		}
		if ival(t, e["duration_ms"]) != 5000 || ival(t, e["tick_interval_ms"]) != 1000 {
			t.Errorf("%s: effect %s is not 5 ticks of 1 s", w.id, str(e["id"]))
		}
		wantBps := int64(300)
		if w.use == "RECOVER_MP" {
			wantBps = 400
		}
		// ISS-263④: 回灵散 restores a share of max MP per tick (max_mp_ratio_bps),
		// not a placeholder flat_value.
		key, other := "max_hp_ratio_bps", "max_mp_ratio_bps"
		if w.use == "RECOVER_MP" {
			key, other = other, key
		}
		if got := ival(t, e[key]); got != wantBps {
			t.Errorf("%s: effect %s %s=%d, want %d", w.id, str(e["id"]), key, got, wantBps)
		}
		for _, k := range []string{other, "flat_value", "stat_id"} {
			if e[k] != nil {
				t.Errorf("%s: effect %s carries %s", w.id, str(e["id"]), k)
			}
		}
	}
}

// 15§6.1: quest items live in the quest container, cannot be traded, dropped
// or sold, and belong to a quest.
func TestP2D03QuestItemsInQuestContainer(t *testing.T) {
	n := 0
	for _, r := range table(t, "item/item_templates") {
		if str(r["category"]) != "QUEST_ITEM" {
			continue
		}
		n++
		if str(r["container"]) != "QUEST" || str(r["quest_id"]) == "" {
			t.Errorf("%s: quest item must be in the quest container with a quest", str(r["id"]))
		}
	}
	if n == 0 {
		t.Error("no quest item for chapter one")
	}
}

// P2-D03: the 炼气 and 筑基 series have 11 equipment templates each (21§2.1,
// §2.2). Each names its own icon (06_data/04§12; ID format 03_content/13§2,
// domain EQP, type ICON), and the icon is on the stage resource list, which
// the placeholder tool's manifest covers (P2-D13), so every one is registered.
func TestP2D03EquipmentIconsRegistered(t *testing.T) {
	iconID := regexp.MustCompile(`^EQP_[A-Z0-9]+_[A-Z0-9]+_ICON_V[0-9]{3}$`)
	scope := map[string]bool{}
	for _, id := range strs(obj(readYAML(t, filepath.Join(repoData, "schema", "_common", "stage_scope.yaml")))["resources"]) {
		scope[id] = true
	}
	count := map[string]int{}
	seen := map[string]string{}
	for _, r := range table(t, "item/equipment_templates") {
		band := str(r["realm_band"])
		if band != "lianqi" && band != "zhuji" {
			continue
		}
		count[band]++
		id, icon := str(r["id"]), str(r["icon_asset_id"])
		switch {
		case !iconID.MatchString(icon):
			t.Errorf("%s: icon_asset_id %q is not an EQP ICON resource ID", id, icon)
		case seen[icon] != "":
			t.Errorf("%s: icon %s already used by %s", id, icon, seen[icon])
		case !scope[icon]:
			t.Errorf("%s: icon %s is not on the stage resource list", id, icon)
		}
		seen[icon] = id
	}
	if count["lianqi"] != 11 || count["zhuji"] != 11 {
		t.Errorf("templates per band %v, want 11 炼气 and 11 筑基", count)
	}
}

// P2-D03: the QR-E transition gear (25§1.1). It has no template table of its
// own: a reward bundle's equipment grant generates it from the slot's G0
// tutorial template (P2-D07). Every grant is 灵品, aptitude 1.00, one T1
// affix, character-bound; the bundle prices it at zero (no equipment value,
// no equipment budget share). Stage P2 is chapter 1 (炼气 only), whose
// QR-E rows are MQ101 (sect weapon, node 1) and MQ103 (robe, node 2) per
// 25§3; the 筑基 pieces start with MQ202 in chapter 2.
func TestP2D03TransitionGearMatchesContract(t *testing.T) {
	type piece struct {
		slot string
		node int64
	}
	got := map[string][]piece{}
	for _, b := range table(t, "quest/reward_bundles") {
		id := str(b["id"])
		grants, _ := b["equipment_grants"].([]any)
		if len(grants) == 0 {
			continue
		}
		if ival(t, b["equipment_expected_value"]) != 0 || ival(t, obj(b["budget_vector"])["equipment"]) != 0 {
			t.Errorf("%s: transition gear priced (equipment_expected_value %v, budget equipment %v), want 0",
				id, b["equipment_expected_value"], obj(b["budget_vector"])["equipment"])
		}
		for _, g := range grants {
			m := obj(g)
			gen := obj(m["tutorial_gen"])
			if str(gen["quality_id"]) != "ling" || ival(t, gen["aptitude_bps"]) != 10000 ||
				ival(t, gen["affix_count"]) != 1 || ival(t, gen["affix_tier"]) != 1 || str(m["binding"]) != "CHARACTER" {
				t.Errorf("%s %s: tutorial_gen %v binding %v, want ling, 10000, 1 affix of tier 1, CHARACTER", id, str(m["slot_id"]), gen, m["binding"])
			}
			got[id] = append(got[id], piece{str(m["slot_id"]), ival(t, gen["node"])})
		}
	}
	for id, want := range map[string]piece{"bundle_mq101": {"weapon", 1}, "bundle_mq103": {"robe", 2}} {
		if len(got[id]) != 1 || got[id][0] != want {
			t.Errorf("%s: QR-E pieces %v, want %v (25§3)", id, got[id], want)
		}
	}
}

// P2-D03: every item template (materials, consumables, quest items) carries
// a name key and a description key that follow loc.item.<id>.<field>; no key
// is used twice. The texts are the client's (web text table).
func TestP2D03ItemLocKeys(t *testing.T) {
	seen := map[string]string{}
	rows := table(t, "item/item_templates")
	if len(rows) != 15 {
		t.Fatalf("%d item templates, want 15", len(rows))
	}
	for _, r := range rows {
		id := str(r["id"])
		for field, want := range map[string]string{"display_name_key": "loc.item." + id + ".name", "desc_key": "loc.item." + id + ".desc"} {
			got := str(r[field])
			if got != want {
				t.Errorf("%s: %s = %q, want %q", id, field, got, want)
			}
			if prev, dup := seen[got]; dup && got != "" {
				t.Errorf("%s: %s %q already used by %s", id, field, got, prev)
			}
			seen[got] = id
		}
	}
}
