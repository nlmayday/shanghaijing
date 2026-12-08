// 物品名文案表（P2-D03 物品模板 data/config/item/item_templates.yaml，键 loc.item.<template_id>.name，经 StackView.name_key 下发）。
// 单独成表随世界分包加载，不进首屏主表。分阶药品名带阶数（总指挥 2026-12-08）。
export const zhCNItems = {
  "loc.item.mat_ref_lq.name": "青石砂",
  "loc.item.mat_ref_zj.name": "玄水铁",
  "loc.item.item_hp_potion_t1.name": "一阶归血散",
  "loc.item.item_hp_potion_t2.name": "二阶归血散",
  "loc.item.item_hp_potion_t3.name": "三阶归血散",
  "loc.item.item_hp_potion_t4.name": "四阶归血散",
  "loc.item.item_hp_potion_t5.name": "五阶归血散",
  "loc.item.item_mp_potion_t1.name": "一阶回灵散",
  "loc.item.item_mp_potion_t2.name": "二阶回灵散",
  "loc.item.item_mp_potion_t3.name": "三阶回灵散",
  "loc.item.item_mp_potion_t4.name": "四阶回灵散",
  "loc.item.item_mp_potion_t5.name": "五阶回灵散",
  "loc.item.item_return_talisman.name": "归营符",
  "loc.item.item_help_flare.name": "求援烟标",
  "loc.item.item_xinglu_jade.name": "行路玉牌",
} as const;

export type ZhCNItems = typeof zhCNItems;
