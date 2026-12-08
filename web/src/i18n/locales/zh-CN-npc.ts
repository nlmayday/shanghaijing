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
  // 青丘驿（P2-D06，后端 2026-12-08 给出）
  "loc.npc.qh_01.name": "陆沉舟",
  "loc.npc.qh_02.name": "白砚",
  "loc.npc.qh_03.name": "顾长林",
  "loc.npc.qh_05.name": "程鹤",
  "loc.npc.qh_06.name": "程掌柜",
  "loc.npc.qh_07.name": "祁小锤",
  "loc.npc.svc.svc_qh_01_quest": "任务",
  "loc.npc.svc.svc_qh_02_soul_repair": "兽魂维修",
  "loc.npc.svc.svc_qh_03_shop": "基础补给",
  "loc.npc.svc.svc_qh_05_quest": "任务",
  "loc.npc.svc.svc_qh_05_transport": "区域传送",
  "loc.npc.svc.svc_qh_06_warehouse": "仓库",
  "loc.npc.svc.svc_qh_06_market": "市场",
  "loc.npc.svc.svc_qh_06_buyback": "出售与回购",
  "loc.npc.svc.svc_qh_07_forge": "炼器",
  "loc.npc.svc.svc_qh_07_shop": "青石砂补差",
  "loc.npc.error.svc_qh_01_quest": "现在不能使用任务。",
  "loc.npc.error.svc_qh_02_soul_repair": "现在不能使用兽魂维修。",
  "loc.npc.error.svc_qh_03_shop": "现在不能使用基础补给。",
  "loc.npc.error.svc_qh_05_quest": "现在不能使用任务。",
  "loc.npc.error.svc_qh_05_transport": "现在不能使用区域传送。",
  "loc.npc.error.svc_qh_06_warehouse": "现在不能使用仓库。",
  "loc.npc.error.svc_qh_06_market": "现在不能使用市场。",
  "loc.npc.error.svc_qh_06_buyback": "现在不能使用出售与回购。",
  "loc.npc.error.svc_qh_07_forge": "现在不能使用炼器。",
  "loc.npc.error.svc_qh_07_shop": "现在不能使用青石砂补差。",
} as const;

export type ZhCNNpc = typeof zhCNNpc;
