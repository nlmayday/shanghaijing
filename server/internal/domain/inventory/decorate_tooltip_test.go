package inventory_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/inventory"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// tooltipView decorates one stack of each kind from the formal configuration:
// a potion (use effect, cooldown), a refine material and a quest item.
func tooltipView(t *testing.T) []*pb.StackView {
	t.Helper()
	c := formalCatalog(t)
	v := &pb.AssetViewSync{Stacks: []*pb.StackView{
		{StackId: "1", TemplateId: "item_hp_potion_t1"},
		{StackId: "2", TemplateId: "mat_ref_lq"},
		{StackId: "3", TemplateId: "item_xinglu_jade"},
		{StackId: "4", TemplateId: "nope"},
	}}
	c.Decorate(v)
	return v.GetStacks()
}

// 物品提示框：堆叠上限取 item_templates.stack_limit_count（药品 99、炼器材料与任务物 999）；查不到模板为 0。
func TestDecorateTooltipStackMax(t *testing.T) {
	s := tooltipView(t)
	for i, want := range []int64{99, 999, 999, 0} {
		if got := s[i].GetStackMax(); got != want {
			t.Errorf("%s stack_max %d, want %d", s[i].GetTemplateId(), got, want)
		}
	}
}

// 用途说明文案键按约定 loc.item.<template_id>.desc；查不到模板为空。
func TestDecorateTooltipDescriptionKey(t *testing.T) {
	s := tooltipView(t)
	for i, want := range []string{"loc.item.item_hp_potion_t1.desc", "loc.item.mat_ref_lq.desc",
		"loc.item.item_xinglu_jade.desc", ""} {
		if got := s[i].GetDescriptionKey(); got != want {
			t.Errorf("%s description_key %q, want %q", s[i].GetTemplateId(), got, want)
		}
	}
}

// 冷却时长是 cooldown_ms_ref 解析后的值（ITEM-CONSUMABLES-V1/potion_cooldown_ms = 30000）；材料、任务物没有冷却为 0。
func TestDecorateTooltipCooldown(t *testing.T) {
	s := tooltipView(t)
	for i, want := range []int64{30000, 0, 0, 0} {
		if got := s[i].GetCooldownMs(); got != want {
			t.Errorf("%s cooldown_ms %d, want %d", s[i].GetTemplateId(), got, want)
		}
	}
}

// 能否卖店取 item_templates.sellable_to_npc：配置写了 true 的材料显示可卖，false 或没写的不可卖。
// 正式配置里药品（买即绑定，卖回价 0）、炼器材料（不以灵石收购）、任务物都不能卖，卖店价为 0
// （24§7.2；商店卖出预览对堆叠同样一律不收）。
func TestDecorateTooltipSellableFollowsConfig(t *testing.T) {
	for _, st := range tooltipView(t) {
		if st.GetSellable() || st.GetSellPrice() != 0 {
			t.Errorf("%s sellable %v price %d, want false and 0", st.GetTemplateId(), st.GetSellable(), st.GetSellPrice())
		}
	}
	src := rowsSource{"item/item_templates": {
		{"template_id": "mat_a", "category": "MATERIAL", "sellable_to_npc": true},
		{"template_id": "mat_b", "category": "MATERIAL", "sellable_to_npc": false},
		{"template_id": "mat_c", "category": "MATERIAL"},
	}}
	c, err := inventory.BindCatalog(src, inventory.Rules{})
	if err != nil {
		t.Fatal(err)
	}
	v := &pb.AssetViewSync{Stacks: []*pb.StackView{{TemplateId: "mat_a"}, {TemplateId: "mat_b"}, {TemplateId: "mat_c"}}}
	c.Decorate(v)
	for i, want := range []bool{true, false, false} {
		if got := v.GetStacks()[i].GetSellable(); got != want {
			t.Errorf("%s sellable %v, want %v", v.GetStacks()[i].GetTemplateId(), got, want)
		}
	}
}

// 冷却参数引用解析不了时拒绝绑定（不吞错、不默认 0）。
func TestBindCatalogRejectsUnresolvableCooldown(t *testing.T) {
	src := rowsSource{"item/item_templates": {
		{"template_id": "p", "category": "CONSUMABLE", "cooldown_group": "CONSUMABLE", "cooldown_ms_ref": "param:NOPE-V1/x"},
	}}
	if _, err := inventory.BindCatalog(src, inventory.Rules{}); err == nil {
		t.Error("unresolvable cooldown_ms_ref bound without error")
	}
}

// 药品的使用效果摘要取 skill/effects 原值：归血散每跳最大气血 300 万分比、5 秒、每 1 秒一跳；
// 回灵散对 mp 取 max_mp_ratio_bps 400。材料、任务物、归营符（没有 use_effect_id）没有使用效果。
func TestDecorateTooltipUseEffect(t *testing.T) {
	s := tooltipView(t)
	hp := s[0].GetUseEffect()
	if hp.GetEffectId() != "potion_hp_regen" || hp.GetSummaryKey() != "loc.item.effect.potion_hp_regen.summary" ||
		hp.GetResourceId() != "hp" || hp.GetAmountBpsPerTick() != 300 || hp.GetAmountFlat() != 0 ||
		hp.GetDurationMs() != 5000 || hp.GetTickMs() != 1000 {
		t.Errorf("hp potion use effect %v", hp)
	}
	for _, st := range s[1:] {
		if st.GetUseEffect() != nil {
			t.Errorf("%s has use effect %v, want none", st.GetTemplateId(), st.GetUseEffect())
		}
	}
	v := &pb.AssetViewSync{Stacks: []*pb.StackView{{TemplateId: "item_mp_potion_t2"}, {TemplateId: "item_return_talisman"}}}
	formalCatalog(t).Decorate(v)
	mp := v.GetStacks()[0].GetUseEffect()
	if mp.GetEffectId() != "potion_mp_regen" || mp.GetResourceId() != "mp" || mp.GetAmountBpsPerTick() != 400 ||
		mp.GetDurationMs() != 5000 || mp.GetTickMs() != 1000 {
		t.Errorf("mp potion use effect %v", mp)
	}
	if e := v.GetStacks()[1].GetUseEffect(); e != nil {
		t.Errorf("return talisman use effect %v, want none (no use_effect_id)", e)
	}
}

// 适用门派取装备模板 allowed_classes 原值：门派武器列出一个门派，通用部位为空（不限门派）；查不到模板为空。
func TestDecorateAllowedClasses(t *testing.T) {
	v := &pb.AssetViewSync{Items: []*pb.ItemInstanceView{
		{InstanceId: "1", TemplateId: "eq_lq_wpn_qm"},
		{InstanceId: "2", TemplateId: "eq_lq_robe"},
		{InstanceId: "3", TemplateId: "nope"},
	}}
	c := formalCatalog(t)
	c.Decorate(v)
	it := v.GetItems()
	if got := it[0].GetAllowedClassIds(); len(got) != 1 || got[0] != "qmj" {
		t.Errorf("eq_lq_wpn_qm allowed classes %v, want [qmj]", got)
	}
	if got := it[1].GetAllowedClassIds(); len(got) != 0 {
		t.Errorf("eq_lq_robe allowed classes %v, want none (any class)", got)
	}
	if got := it[2].GetAllowedClassIds(); len(got) != 0 {
		t.Errorf("unknown template allowed classes %v, want none", got)
	}
	// 每个视图拿到自己的切片，改一个不影响下一次装饰。
	if len(it[0].AllowedClassIds) > 0 {
		it[0].AllowedClassIds[0] = "x"
	}
	again := &pb.AssetViewSync{Items: []*pb.ItemInstanceView{{InstanceId: "4", TemplateId: "eq_lq_wpn_qm"}}}
	c.Decorate(again)
	if got := again.GetItems()[0].GetAllowedClassIds(); len(got) != 1 || got[0] != "qmj" {
		t.Errorf("allowed classes shared between views: %v", got)
	}
}

// use_effect_id 指向不存在的 skill/effects 行时拒绝绑定。
func TestBindCatalogRejectsUnknownUseEffect(t *testing.T) {
	src := rowsSource{"item/item_templates": {
		{"template_id": "p", "category": "CONSUMABLE", "use_kind": "RECOVER_HP", "use_effect_id": "nope"},
	}}
	if _, err := inventory.BindCatalog(src, inventory.Rules{}); err == nil {
		t.Error("unknown use_effect_id bound without error")
	}
}
