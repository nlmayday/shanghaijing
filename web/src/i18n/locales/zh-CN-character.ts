// 角色面板的文案表（P2 界面骨架，UI-CHAR-001）。单独成表，随角色分包懒加载，不进首屏。键名规则同 zh-CN.ts。
// 部位名 loc.item.slot.<部位 id> 与 data/config/item/slots.yaml 的 display_name_key 同一套写法。
export const zhCNCharacter = {
  "loc.ui.char.title": "角色",
  "loc.ui.char.slots": "装备栏",
  "loc.ui.char.attrs": "属性",
  "loc.ui.char.detail": "装备详情",
  "loc.ui.char.detail_hint": "选择一件装备查看详情",
  "loc.ui.char.detail_bound": "已绑定",
  "loc.ui.char.detail_slot": "部位：{slot}",
  "loc.ui.char.overflow": "溢出 {value}（不生效）",
  "loc.ui.char.attr.hp_max": "生命上限",
  "loc.ui.char.attr.mp_max": "灵力上限",
  "loc.ui.char.attr.attack": "攻击",
  "loc.ui.char.attr.defense": "防御",
  "loc.ui.char.attr.crit_rate": "暴击率",
  "loc.ui.char.attr.crit_damage": "暴击伤害",
  "loc.item.slot.weapon": "武器",
  "loc.item.slot.robe": "道袍",
  "loc.item.slot.crown": "头冠",
  "loc.item.slot.bracer": "护腕",
  "loc.item.slot.boots": "靴子",
  "loc.item.slot.necklace": "项链",
  "loc.item.slot.ring": "戒指",
  "loc.item.slot.pendant": "玉佩",
  "loc.ui.char.gallery_title": "界面 UI-CHAR-001 角色总览",
  "loc.ui.char.sample.sword": "青锋剑",
  "loc.ui.char.sample.robe": "云纹道袍",
  "loc.ui.char.sample.ring": "赤玉戒",
  "loc.ui.char.sample.error": "角色属性没有取到：网络中断。属性和装备没有变化。恢复连接后会自动刷新。",
  "loc.ui.char.sample.disabled": "客户端版本过旧：角色页暂不可用，刷新页面更新后再打开。属性和装备没有变化。",
} as const;

export type ZhCNCharacter = typeof zhCNCharacter;
