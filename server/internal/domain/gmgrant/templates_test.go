package gmgrant

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
)

// fakeSource serves fixed active rows per table.
type fakeSource map[string][]map[string]any

func (f fakeSource) Hash() string { return "h" }

func (f fakeSource) Tables() []string { return nil }

func (f fakeSource) ActiveRows(table string) []map[string]any { return f[table] }

func (f fakeSource) ParamSet(string) (gamedata.ParamSet, bool) { return gamedata.ParamSet{}, false }

// Qualities whose natural_source_rule is DROP_ONLY come only from natural
// drops; the binding reads the rule, not fixed quality IDs.
func TestBindTemplatesDropOnlyQualities(t *testing.T) {
	src := fakeSource{"item/qualities": {
		{"id": "ling", "quality_id": "ling", "natural_source_rule": "DROP_OR_CRAFT"},
		{"id": "xian", "quality_id": "xian", "natural_source_rule": "DROP_ONLY"},
		{"id": "zhen", "quality_id": "zhen", "natural_source_rule": "DROP_ONLY"},
	}}
	tpl := BindTemplates(src)
	for q, want := range map[string]bool{"ling": false, "xian": true, "zhen": true, "none": false} {
		if got := tpl.DropOnly(q); got != want {
			t.Errorf("%s: drop only %v, want %v", q, got, want)
		}
	}
	if !NewTemplates(nil, nil).WithDropOnly("shen").DropOnly("shen") {
		t.Error("WithDropOnly ignored")
	}
}
