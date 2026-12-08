// NPC 内容文案表（P2-C14）：NPC 名（loc.npc.<npc_id 去掉 npc_ 前缀>.name，配置 npcs.yaml 的 display_name_key）、
// 服务名（shops.yaml 的 display_name_key，经 NpcServiceEntry.name_key 下发）与按服务类型的通用名。
// 单独成表随世界分包加载，不进首屏主表。正式 NPC 由 P2-D06 录入配置后在这里补名字（npc-names.test.ts 检查覆盖）。
export const zhCNNpc = {
  "loc.npc.generic.name": "NPC",
  "loc.npc.svc_type.shop": "商店",
  "loc.npc.svc_type.warehouse": "仓库",
  "loc.npc.svc_type.market": "市场",
  "loc.npc.svc_type.forge": "炼器",
  "loc.npc.svc_type.soul_repair": "兽魂修复",
  "loc.npc.svc_type.transport": "传送",
  "loc.npc.svc_type.quest": "任务",
  "loc.npc.svc_type.buyback": "出售与回购",
} as const;

export type ZhCNNpc = typeof zhCNNpc;
