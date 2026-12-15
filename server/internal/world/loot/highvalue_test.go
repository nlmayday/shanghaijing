package loot

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
)

// The high value rules come from loot/high_value_rules (ISS-286): 宝品 and
// above equipment, every soul, set pieces and unique pieces; nothing else.
func TestHighValueRulesFromConfig(t *testing.T) {
	_, r := repoConfig(t)
	eq := func(q, set, unique string) lootplan.Drop {
		return lootplan.Drop{Kind: lootplan.RollEquipment, Item: instance.Item{Kind: instance.KindEquipment, TemplateID: "eq_lq_wpn_qm"},
			Equipment: &instance.Equipment{QualityID: q, SetID: set, UniqueID: unique}}
	}
	stack := func(tpl string) lootplan.Drop {
		return lootplan.Drop{Kind: lootplan.RollMaterial, Item: instance.Item{Kind: instance.KindStack, TemplateID: tpl}}
	}
	cases := []struct {
		name string
		d    lootplan.Drop
		want bool
	}{
		{"凡品", eq("fan", "", ""), false},
		{"灵品", eq("ling", "", ""), false},
		{"宝品", eq("bao", "", ""), true},
		{"仙品", eq("xian", "", ""), true},
		{"神品", eq("shen", "", ""), true},
		{"凡品套装件", eq("fan", "set_x", ""), true},
		{"凡品唯一件", eq("fan", "", "uq_x"), true},
		{"兽魂", lootplan.Drop{Kind: lootplan.RollSoul}, true},
		{"材料", stack("mat_ref_lq"), false},
		{"消耗品", stack("item_hp_potion_t1"), false},
	}
	for _, c := range cases {
		if got := r.HighValue(c.d); got != c.want {
			t.Errorf("%s: high value = %v, want %v", c.name, got, c.want)
		}
	}
}

// Without the rule table the planner does not bind: no high value rule is
// written in code.
func TestHighValueRulesMissingIsAnError(t *testing.T) {
	snap, _ := repoConfig(t)
	if _, err := RulesFrom(withoutTable{Source: snap, table: highValueTable}); err == nil {
		t.Fatal("rules bound without loot/high_value_rules")
	}
}

// Stacks live on the ground by their template category (15 §6.4; ISS-294:
// consumables and quest items as materials for now), equipment and souls by
// theirs; the drop kind follows the category.
func TestGroundTTLAndKindByCategory(t *testing.T) {
	_, r := repoConfig(t)
	cases := []struct {
		kind lootplan.RollKind
		tpl  string
		ttl  int64
		dk   string
	}{
		{lootplan.RollEquipment, "eq_lq_wpn_qm", 120000, "EQUIPMENT"},
		{lootplan.RollSoul, "", 120000, "SOUL"},
		{lootplan.RollMaterial, "mat_ref_lq", 60000, "MATERIAL"},
		{lootplan.RollMaterial, "item_hp_potion_t1", 60000, "CONSUMABLE"},
	}
	for _, c := range cases {
		if got := r.GroundTTL.Of(c.kind, r.Categories[c.tpl]); got != c.ttl {
			t.Errorf("%s %s: ttl %d, want %d", c.kind, c.tpl, got, c.ttl)
		}
		if got := r.DropKind(c.kind, c.tpl); got != c.dk {
			t.Errorf("%s %s: kind %s, want %s", c.kind, c.tpl, got, c.dk)
		}
	}
	if r.Names["mat_ref_lq"] != "loc.item.mat_ref_lq.name" || r.Names["eq_lq_wpn_qm"] != "loc.item.eq_lq_wpn_qm.name" {
		t.Errorf("name keys %q %q", r.Names["mat_ref_lq"], r.Names["eq_lq_wpn_qm"])
	}
}

// Icons are the templates' icon_asset_id as configured, item and equipment
// tables alike; they do not follow the template ID (potions share one).
func TestRulesIconsFromTemplates(t *testing.T) {
	_, r := repoConfig(t)
	want := map[string]string{
		"item_hp_potion_t1": "EQP_SHOPHP01_DEFAULT_ICON_V001",
		"eq_lq_wpn_qm":      "EQP_EQLQWPNQM_DEFAULT_ICON_V001",
	}
	for id, icon := range want {
		if got := r.Icons[id]; got != icon {
			t.Errorf("icon of %s = %q, want %q", id, got, icon)
		}
	}
	if got := r.Icons["no_such_template"]; got != "" {
		t.Errorf("unknown template icon %q", got)
	}
}

// Every drop of a plan carries the configured high value verdict and the
// ground lifetime of its category, counted from the kill.
func TestPlanDropsCarryHighValueAndTTL(t *testing.T) {
	_, r := repoConfig(t)
	seenHigh, seenLow := false, false
	for death := uint64(1); death <= 3000 && !(seenHigh && seenLow); death++ {
		p := plan(t, r, engagement(death, "elite", 9))
		for _, d := range p.Drops {
			want := r.HighValue(d)
			if d.HighValue != want {
				t.Fatalf("death %d drop %d: high value %v, want %v", death, d.DropID, d.HighValue, want)
			}
			if d.ExpiresAtUnixMs != p.KilledAtUnixMs+r.GroundTTL.Of(d.Kind, r.Categories[d.Item.TemplateID]) {
				t.Fatalf("death %d drop %d: expires %d", death, d.DropID, d.ExpiresAtUnixMs)
			}
			if d.Kind == lootplan.RollEquipment {
				seenHigh, seenLow = seenHigh || want, seenLow || !want
			}
		}
	}
	if !seenHigh || !seenLow {
		t.Fatalf("no mix of high value and plain equipment drops (high %v, plain %v)", seenHigh, seenLow)
	}
}

// withoutTable hides one table.
type withoutTable struct {
	bind.Source
	table string
}

func (w withoutTable) Tables() []string {
	return slices.DeleteFunc(slices.Clone(w.Source.Tables()), func(t string) bool { return t == w.table })
}

func (w withoutTable) ActiveRows(table string) []map[string]any {
	if table == w.table {
		return nil
	}
	return w.Source.ActiveRows(table)
}
