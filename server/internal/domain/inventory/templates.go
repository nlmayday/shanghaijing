package inventory

import "github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"

// TemplatesTable holds the non-equipment item templates (P2-S02).
const TemplatesTable = "item/item_templates"

// Templates are the item templates the bag handlers read.
type Templates struct {
	stack     map[string]int64
	category  map[string]string
	droppable map[string]bool
	useClosed map[string]bool // known templates: true when use_closed
	useKind   map[string]string
}

// BindTemplates reads item/item_templates.
func BindTemplates(src bind.Source) Templates {
	t := Templates{stack: map[string]int64{}, category: map[string]string{}, droppable: map[string]bool{},
		useClosed: map[string]bool{}, useKind: map[string]string{}}
	for _, r := range src.ActiveRows(TemplatesTable) {
		id, _ := r["template_id"].(string)
		if id == "" {
			continue
		}
		t.useKind[id], _ = r["use_kind"].(string)
		t.droppable[id], _ = r["droppable"].(bool)
		t.useClosed[id], _ = r["use_closed"].(bool)
		if n, ok := r["stack_limit_count"].(int64); ok {
			t.stack[id] = n
		}
		if c, ok := r["category"].(string); ok {
			t.category[id] = c
		}
	}
	return t
}

// Category implements StackTemplates.
func (t Templates) Category(template string) (string, bool) {
	c, ok := t.category[template]
	return c, ok
}

// Droppable implements StackTemplates.
func (t Templates) Droppable(template string) bool { return t.droppable[template] }

// UseClosed implements StackTemplates.
func (t Templates) UseClosed(template string) bool {
	closed, known := t.useClosed[template]
	return closed || !known
}

// UseKind implements StackTemplates.
func (t Templates) UseKind(template string) string { return t.useKind[template] }

// StackLimit implements StackTemplates.
func (t Templates) StackLimit(template string) (int64, bool) {
	n, ok := t.stack[template]
	return n, ok
}
