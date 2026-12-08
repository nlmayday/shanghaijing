package inventory_test

import (
	"fmt"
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

// 可否丢弃取 item_templates.droppable（ISS-264）；“暂未开放使用”取 use_closed（等 P2-A16）。
// 不认识的模板既不能丢也按未开放处理。
func TestTemplatesDroppableAndUseClosed(t *testing.T) {
	src := rowsSource{"item/item_templates": {
		{"template_id": "item_hp_potion_t1", "droppable": true, "use_closed": true},
		{"template_id": "mat_keep", "droppable": false},
		{"template_id": "mat_ref_lq", "droppable": true},
	}}
	tp := inventory.BindTemplates(src)
	if !tp.Droppable("item_hp_potion_t1") || tp.Droppable("mat_keep") || tp.Droppable("nope") {
		t.Error("droppable flags wrong")
	}
	if !tp.UseClosed("item_hp_potion_t1") || tp.UseClosed("mat_ref_lq") || !tp.UseClosed("nope") {
		t.Error("use_closed flags wrong")
	}
}

// 正式配置：归营符、求援烟标仍标“暂未开放使用”；归血散与回灵散各阶由 P2-A16 接上冷却与效果后开放
// （总指挥 2026-12-08）。
func TestFormalConsumablesUseClosed(t *testing.T) {
	tp := inventory.BindTemplates(formalSnapshot(t))
	for _, id := range []string{"item_return_talisman", "item_help_flare"} {
		if !tp.UseClosed(id) {
			t.Errorf("%s is not marked use_closed", id)
		}
	}
	for tier := 1; tier <= 5; tier++ {
		for _, id := range []string{fmt.Sprintf("item_hp_potion_t%d", tier), fmt.Sprintf("item_mp_potion_t%d", tier)} {
			if tp.UseClosed(id) {
				t.Errorf("%s is still use_closed after P2-A16", id)
			}
		}
	}
	if !tp.Droppable("mat_ref_lq") || tp.Droppable("item_xinglu_jade") {
		t.Error("formal droppable: refine material droppable, quest jade not")
	}
}
