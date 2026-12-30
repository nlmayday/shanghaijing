package schema

import (
	"slices"
	"testing"
)

// P2-D06 (ISS-401, 总指挥 2026-12-30): code lists reuse existing enums; the
// configuration check needs to read a table's enum by field name, top level
// or nested, and the table's own x- extension keys.
func TestTableEnum(t *testing.T) {
	reg := repoRegistry(t)
	cases := map[string]struct {
		table, field string
		has          string
	}{
		"top level": {"item/item_templates", "category", "MATERIAL"},
		"nested":    {"affix/budgets", "equipment_type", "SET_MEMBER"},
		"in items":  {"eco/currencies", "currency_id", "SOUL_ESSENCE"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			tb, ok := reg.Table(c.table)
			if !ok {
				t.Fatalf("no table %s", c.table)
			}
			got, ok := tb.Enum(c.field)
			if !ok || !slices.Contains(got, c.has) {
				t.Fatalf("%s.%s enum %v %v, want it to hold %s", c.table, c.field, got, ok, c.has)
			}
		})
	}
	tb, _ := reg.Table("item/item_templates")
	if _, ok := tb.Enum("no_such_field"); ok {
		t.Fatal("an unknown field has no enum")
	}
	if v := tb.Extension("x-no-such-key"); v != nil {
		t.Fatalf("an absent extension is nil, got %v", v)
	}
	bb, _ := reg.Table("npc/buyback")
	if bb.Extension("x-code-sources") == nil {
		t.Fatal("npc/buyback: x-code-sources missing")
	}
}
