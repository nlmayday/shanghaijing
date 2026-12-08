package inventory

import "github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"

// TemplatesTable holds the non-equipment item templates (P2-S02).
const TemplatesTable = "item/item_templates"

// Templates are the item templates the bag handlers read.
type Templates struct {
	stack map[string]int64
}

// BindTemplates reads item/item_templates.
func BindTemplates(src bind.Source) Templates {
	t := Templates{stack: map[string]int64{}}
	for _, r := range src.ActiveRows(TemplatesTable) {
		id, _ := r["template_id"].(string)
		if n, ok := r["stack_limit_count"].(int64); ok && id != "" {
			t.stack[id] = n
		}
	}
	return t
}

// StackLimit implements StackLimits.
func (t Templates) StackLimit(template string) (int64, bool) {
	n, ok := t.stack[template]
	return n, ok
}
