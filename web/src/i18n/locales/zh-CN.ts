// 简体中文文案表。键名：loc.<域>.<对象>[.<字段>]，与配置表的本地化键同一套写法。
// 客户端自己的界面文案用 loc.ui.*，错误码文案用 loc.err.*；配置内容（技能名等）的文案由配置的本地化资源提供。
// 错误文案结构：发生了什么 + 为什么 + 资产是否变化 + 下一步（04_ux/02 §7）。
export const zhCN = {
  "loc.ui.app.title": "山海玄劫",
  "loc.ui.app.loading": "加载中",
  "loc.ui.app.not_found": "页面不存在",
  "loc.ui.app.back_home": "返回首页",
  "loc.ui.home.enter_world": "进入世界原型",
  "loc.ui.home.open_panel": "打开示例面板",
  "loc.ui.home.open_gallery": "控件样张",
  "loc.ui.world.placeholder": "世界原型",
  "loc.ui.panel_demo.title": "示例面板",

  "loc.err.unspecified": "操作未完成：原因未知。结果以服务器记录为准，请刷新后再决定是否重试。",
  "loc.err.invalid_argument": "操作未完成：提交的内容不符合要求。未发生资产变化。请检查后重试。",
  "loc.err.not_implemented": "该功能尚未开放。未发生资产变化。",
  "loc.err.version_incompatible": "客户端版本过旧，无法继续。未发生资产变化。请更新后重新进入。",
  "loc.err.internal": "服务器处理出错。结果以服务器记录为准，请刷新后再决定是否重试；持续出现请联系客服。",
  "loc.err.unknown": "操作未完成：出现了当前版本无法识别的错误。结果以服务器记录为准，请更新客户端后再试。",
} as const;

export type ZhCN = typeof zhCN;
