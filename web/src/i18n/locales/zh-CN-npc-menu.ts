// NPC 服务菜单面板的文案表（P2-C14）。单独成表，随 NPC 菜单分包懒加载。键名规则同 zh-CN.ts。
// 错误与提示按“发生了什么、为什么、资产是否变化、下一步”的结构写（04_ux/02 §7）。
export const zhCNNpcMenu = {
  "loc.ui.npc.hint": "选择要办理的事项。",
  "loc.ui.npc.empty": "这位 NPC 现在没有可办理的事项。没有发生资产变化。",
  "loc.ui.npc.soon": "即将开放",
  "loc.ui.npc.gallery_title": "NPC 服务菜单",
  "loc.ui.npc.sample.name": "青丘驿掌柜",
  "loc.ui.npc.sample.error": "离 NPC 太远，菜单没有打开，物品和灵石没有变化。走近 NPC 后再试。",
  "loc.ui.npc.sample.combat": "战斗中不能执行这项操作，物品和灵石没有变化。脱离战斗后再试。",
} as const;

export type ZhCNNpcMenu = typeof zhCNNpcMenu;
