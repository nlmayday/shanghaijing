package check

import (
	"strings"
	"testing"
)

// ISS-401 (总指挥 2026-12-30): a code list (npc/buyback item_filter and
// protection) reuses existing enums wherever one fits; each value is either
// mapped to the existing enum it comes from (x-code-sources, verified against
// that enum) or listed as a newly made code (x-new-codes). CFG-X-CODE-REUSE.

func fakeEnums(table, field string) ([]string, bool) {
	m := map[string][]string{
		"item/item_templates#category": {"MATERIAL", "CONSUMABLE", "QUEST_ITEM"},
	}
	v, ok := m[table+"#"+field]
	return v, ok
}

// fakeElsewhere finds a code in an existing enum of another table.
func fakeElsewhere(code string) (string, bool) {
	for _, v := range []string{"MATERIAL", "CONSUMABLE", "QUEST_ITEM"} {
		if v == code {
			return "item/item_templates#category", true
		}
	}
	return "", false
}

func TestCodeReuseAccepted(t *testing.T) {
	errs := codeReuse("npc/buyback", "item_filter", []string{"MATERIAL", "QUEST_ITEM", "NEW_ONE", "LOCKED"},
		map[string]string{"MATERIAL": "item/item_templates#category", "QUEST_ITEM": "item/item_templates#category", "LOCKED": "proto:SellBlockReason"},
		[]string{"NEW_ONE"}, fakeEnums, fakeElsewhere)
	if len(errs) > 0 {
		t.Fatalf("unexpected: %v", errs)
	}
}

func TestCodeReuseRejected(t *testing.T) {
	cases := map[string]struct {
		enum    []string
		sources map[string]string
		newOnes []string
		want    string
	}{
		"value of no source":     {[]string{"MATERIAL", "ORPHAN"}, map[string]string{"MATERIAL": "item/item_templates#category"}, nil, "ORPHAN"},
		"source lacks the value": {[]string{"SOUL"}, map[string]string{"SOUL": "item/item_templates#category"}, nil, "SOUL"},
		"unknown source enum":    {[]string{"MATERIAL"}, map[string]string{"MATERIAL": "item/item_templates#kind"}, nil, "item/item_templates#kind"},
		"new code that exists":   {[]string{"MATERIAL"}, nil, []string{"MATERIAL"}, "MATERIAL"},
		"both reused and new":    {[]string{"X"}, map[string]string{"X": "proto:SellBlockReason"}, []string{"X"}, "X"},
		"listed but not in enum": {[]string{"MATERIAL"}, map[string]string{"MATERIAL": "item/item_templates#category"}, []string{"GHOST"}, "GHOST"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			errs := codeReuse("npc/buyback", "item_filter", c.enum, c.sources, c.newOnes, fakeEnums, fakeElsewhere)
			if !strings.Contains(strings.Join(errs, "\n"), c.want) {
				t.Fatalf("want an error naming %s, got %v", c.want, errs)
			}
		})
	}
}

// The repository schemas (npc/buyback among them) pass.
func TestCodeReuseRepository(t *testing.T) {
	f := newFixture(t)
	c, ok := Default().Get(ExtraCodeReuse)
	if !ok {
		t.Fatal("CFG-X-CODE-REUSE not registered")
	}
	mustPass(t, c.Run(f.context()))
}
