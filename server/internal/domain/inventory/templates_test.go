package inventory_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/inventory"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
)

// rowsSource is a bind.Source of fixed rows.
type rowsSource map[string][]map[string]any

func (s rowsSource) Hash() string                              { return "h" }
func (s rowsSource) Tables() []string                          { return nil }
func (s rowsSource) ActiveRows(table string) []map[string]any  { return s[table] }
func (s rowsSource) ParamSet(string) (gamedata.ParamSet, bool) { return gamedata.ParamSet{}, false }

// 堆叠上限取自 item/item_templates.stack_limit_count；不认识的模板返回 false。
func TestTemplatesStackLimit(t *testing.T) {
	src := rowsSource{"item/item_templates": {
		{"template_id": "item_hp_potion", "stack_limit_count": int64(99)},
		{"template_id": "item_qingshi_sand", "stack_limit_count": int64(999)},
	}}
	tp := inventory.BindTemplates(src)
	if n, ok := tp.StackLimit("item_hp_potion"); !ok || n != 99 {
		t.Errorf("potion limit %d %v, want 99", n, ok)
	}
	if n, ok := tp.StackLimit("item_qingshi_sand"); !ok || n != 999 {
		t.Errorf("sand limit %d %v, want 999", n, ok)
	}
	if _, ok := tp.StackLimit("nope"); ok {
		t.Error("unknown template has a limit")
	}
}
