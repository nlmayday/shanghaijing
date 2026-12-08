package inventory_test

import (
	"slices"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/domain/inventory"
)

// ISS-261：整理顺序设计未给，占位顺序放在配置（sort.order_ids），代码不写死。
// 占位顺序：装备在前，再按模板、绑定、来源类别、到期时间、数量多者在前，最后按 ID。
func TestSortOrderFromConfig(t *testing.T) {
	r, err := inventory.BindRules(formalSnapshot(t))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"kind", "template_id", "binding", "source_class", "expires_at", "amount_desc"}
	if !slices.Equal(r.SortKeys, want) {
		t.Fatalf("sort keys %v, want %v", r.SortKeys, want)
	}
	order, err := inventory.SortOrder(r.SortKeys)
	if err != nil {
		t.Fatal(err)
	}
	soon := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	items := []instance.Item{
		{ID: 1, Kind: instance.KindStack, TemplateID: "b", Amount: 5},
		{ID: 2, Kind: instance.KindStack, TemplateID: "a", Amount: 5},
		{ID: 3, Kind: instance.KindEquipment, TemplateID: "z", Amount: 1},
		{ID: 4, Kind: instance.KindStack, TemplateID: "a", Amount: 9},
		{ID: 5, Kind: instance.KindStack, TemplateID: "a", Amount: 9, ExpiresAt: soon},
		{ID: 6, Kind: instance.KindStack, TemplateID: "a", Amount: 9},
	}
	slices.SortStableFunc(items, order)
	var ids []int64
	for _, it := range items {
		ids = append(ids, it.ID)
	}
	// Zero expiry (never expires) sorts before a set expiry, and expiry comes
	// before amount; equal items keep ID order.
	if !slices.Equal(ids, []int64{3, 4, 6, 2, 5, 1}) {
		t.Errorf("sorted ids %v", ids)
	}
	if _, err := inventory.SortOrder([]string{"kind", "colour"}); err == nil {
		t.Error("unknown sort key accepted")
	}
}
