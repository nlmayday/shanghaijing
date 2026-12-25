// 进游戏以后用的通用文案（总指挥 2026-12-25 首屏拆分）：游戏内错误码、技能、境界、物品、对比、对话等。
// 随世界分包加载，加载时登记进 i18n/index.ts 的 t()（见 i18n/world-copy.ts），不进首屏。键名规则同 zh-CN.ts。
export const zhCNWorld = {
  "loc.ui.quality.fan": "凡品",
  "loc.ui.quality.ling": "灵品",
  "loc.ui.quality.bao": "宝品",
  "loc.ui.quality.xian": "仙品",
  "loc.ui.quality.shen": "神品",

  "loc.ui.world.fps": "帧率 {fps}",
  "loc.ui.world.units": "单位 {count}",
  "loc.ui.world.no_session": "尚未进入世界，请回到角色选择页点击进入。",
  "loc.ui.world.failed": "世界画面初始化失败，请确认浏览器支持 WebGL 后刷新。",

  "loc.ui.world.position": "位置 {x}, {y}",
  "loc.ui.world.unit_count": "模拟怪物",
  "loc.ui.world.zones": "区域调试色",
  "loc.ui.world.simulated": "模拟数据源",
  "loc.ui.world.map_mismatch": "地图数据版本与服务器不一致，请刷新页面。",
  "loc.ui.world.unreachable": "无法到达该位置",
  "loc.ui.world.path_failed": "前方无路可走，已停止寻路",
  "loc.world.respawn.respawn_qh": "青丘驿",
  "loc.world.respawn.respawn_bs": "泽畔寨",
  "loc.world.respawn.respawn_sh": "归命阵",
  "loc.world.respawn.respawn_cy": "赤炎关",
  "loc.ui.world.cast_interrupted": "施法被打断",
  "loc.status.stun.name": "眩晕",
  "loc.status.knockup.name": "击飞",
  "loc.status.fear.name": "恐惧",
  "loc.status.daze.name": "震慑",
  "loc.status.root.name": "定身",
  "loc.status.knockback.name": "击退",
  "loc.status.silence.name": "沉默",
  "loc.status.disarm.name": "缴械",
  "loc.status.slow.name": "减速",
  "loc.status.flaw.name": "破绽",
  "loc.status.sword_qi.name": "剑气",
  "loc.status.shield.name": "护盾",
  "loc.status.super_armor.name": "霸体",
} as const;

export type ZhCNWorld = typeof zhCNWorld;
