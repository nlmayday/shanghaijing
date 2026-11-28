package schema

import (
	"testing"
)

// DEC-2026-087: cooldown group names must be a registered upper-case enum;
// a lower-case or unregistered name is rejected by the schema
// (make data-check).
func TestCooldownGroupEnum(t *testing.T) {
	reg := repoRegistry(t)
	cases := []struct {
		table string
		set   func(row map[string]any, g string)
	}{
		{"set/effects", func(row map[string]any, g string) { row["cooldown_group"] = g }},
		{"affix/exclusions", func(row map[string]any, g string) { row["conflict_cooldown_groups"] = []any{g} }},
	}
	for _, c := range cases {
		tb, ok := reg.Table(c.table)
		if !ok {
			t.Fatalf("table %s missing", c.table)
		}
		file, doc := exampleFor(t, c.table)
		for g, valid := range map[string]bool{"SAVE": true, "save": false, "life_saving": false, "NOT_A_GROUP": false} {
			d := cloneDoc(doc.(map[string]any))
			c.set(d["rows"].([]any)[0].(map[string]any), g)
			if is := tb.ValidateDoc(file, d); (len(is) == 0) != valid {
				t.Errorf("%s cooldown group %q: issues %v, want valid=%v", c.table, g, is, valid)
			}
		}
	}
}
