// NPC 服务菜单面板的文案表（P2-C14）。单独成表，随 NPC 菜单分包懒加载。键名规则同 zh-CN.ts。
// 打开 NPC 菜单不涉及资产，提示只写“发生了什么、下一步”，不写“物品和灵石没有变化”（总指挥 2026-12-08）。
export const zhCNNpcMenu = {
  "loc.ui.npc.greet": "客官，有什么需要帮忙的？",
  "loc.ui.npc.leave": "离开",
  "loc.ui.npc.block.out_of_range.tag": "太远",
  "loc.ui.npc.block.out_of_range.text": "离 NPC 太远，走近后再试。",
  "loc.ui.npc.block.combat.tag": "战斗中",
  "loc.ui.npc.block.combat.text": "战斗中不能办理，脱离战斗后再试。",
  "loc.ui.npc.block.dead.tag": "已倒下",
  "loc.ui.npc.block.dead.text": "倒下时不能办理，复活后再试。",
  "loc.ui.npc.block.channeling.tag": "读条中",
  "loc.ui.npc.block.channeling.text": "正在读条，读条结束后再试。",
  "loc.ui.npc.block.pending.tag": "处理中",
  "loc.ui.npc.block.pending.text": "上一笔操作还在处理中，完成后再试。",
  "loc.ui.npc.block.busy.tag": "忙碌中",
  "loc.ui.npc.block.busy.text": "正在切换地图，稍后再试。",
  "loc.ui.npc.block.gone.tag": "已离开",
  "loc.ui.npc.block.gone.text": "这位 NPC 已不在附近。",
  "loc.ui.npc.block.timeout.tag": "无回应",
  "loc.ui.npc.block.timeout.text": "没有收到回应，请重试。",
  "loc.ui.npc.block.other.tag": "暂不可用",
  "loc.ui.npc.block.other.text": "现在不能办理，稍后再试。",
  // P2-C08 NPC 处接取与交付任务。
  "loc.ui.npc.quest.tag.accept": "可接",
  "loc.ui.npc.quest.tag.submit": "可交付",
  "loc.ui.npc.quest.tag.choose": "对话",
  "loc.ui.npc.quest.locked.tag": "需达到第 {node} 节点",
  "loc.ui.npc.quest.locked.text": "境界达到第 {node} 节点后才能接取。",
  "loc.ui.npc.quest.accept": "接受任务",
  "loc.ui.npc.quest.submit": "交付任务",
  "loc.ui.npc.quest.next": "继续",
  "loc.ui.npc.quest.faction_tag": "{faction}传讯",
  "loc.ui.npc.quest.back": "返回",
  "loc.ui.npc.gallery_title": "NPC 服务菜单",
  "loc.ui.npc.sample.name": "青丘驿掌柜",
} as const;

export type ZhCNNpcMenu = typeof zhCNNpcMenu;
