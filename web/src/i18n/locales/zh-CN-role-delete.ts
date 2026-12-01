// 删除角色与恢复的文案表（P2-C11，UI-ROLE-003）。单独成表，随选角分包加载，不进首屏。键名规则同 zh-CN.ts。
export const zhCNRoleDelete = {
  "loc.ui.role_del.open": "删除角色",
  "loc.ui.role_del.title": "删除角色",
  "loc.ui.role_del.ok": "确认删除",
  "loc.ui.role_del.result": "进入 {days} 日回收期：期间不能登录，资产保持原状态，可免费恢复到原槽位；到期后永久删除。",
  "loc.ui.role_del.quota": "每个账号 {days} 日内最多发起 {limit} 次删除，已发起 {used} 次。",
  "loc.ui.role_del.quota_next": "下一次可删除时间：{at}",
  "loc.ui.role_del.reauth": "确认后还需要再次验证身份。",
  "loc.ui.role_del.blocks": "暂时不能删除：",
  "loc.ui.role_del.block.sect_leader": "你是宗主：先完成转让、继任或解散。",
  "loc.ui.role_del.block.bounty": "你发布的个人悬赏还在进行：先取消或等待到期。",
  "loc.ui.role_del.block.vein_roster": "你在灵脉战名单里：先退出名单。",
  "loc.ui.role_del.block.online": "角色正在线上或结算中：下线结算完成后再试。",
  "loc.ui.role_del.block.quota": "已达到删除次数上限：到下一次可删除时间后再试。",
  "loc.ui.role_del.note.market_escrow": "市场托管中的订单会继续结算。",
  "loc.ui.role_del.note.dividend": "已确认的分红会继续发放。",
  "loc.ui.role_del.recycle_tag": "回收期中",
  "loc.ui.role_del.left": "剩余 {days} 天 {hours} 小时 {minutes} 分",
  "loc.ui.role_del.purge_at": "到期永久删除：{at}",
  "loc.ui.role_del.restore": "恢复角色",
  "loc.ui.role_del.restore_block.no_slot": "没有空槽：先释放一个槽位再恢复。",
  "loc.ui.role_del.gallery_title.delete": "删除角色确认",
  "loc.ui.role_del.gallery_title.recycle": "回收期与恢复",
  "loc.ui.role_del.sample.failed": "服务繁忙，角色未删除，请稍后重试。",
  "loc.ui.role_del.sample.restore_failed": "服务繁忙，角色未恢复，请稍后重试。",
} as const;

export type ZhCNRoleDelete = typeof zhCNRoleDelete;
