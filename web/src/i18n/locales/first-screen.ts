// 首屏文案表白名单（总指挥 2026-12-25）：主文案表（zh-CN.ts）随登录前分包下载，只放登录、选角、建角、
// 通用错误码与这几屏共用的控件要用的文案。进游戏以后用的放世界文案表（zh-CN-world.ts），样张页用的放样张文案表。
// 以“.”或“_”结尾的是前缀，其余是完整的键。copy-split.test.ts 检查主文案表不出这个范围。
export const FIRST_SCREEN_PREFIXES: readonly string[] = [
  // 应用外壳、登录、启动检查、资源过期、横屏提示
  "loc.ui.app.",
  "loc.ui.home.",
  "loc.ui.panel_demo.",
  "loc.ui.credits.",
  "loc.ui.login.",
  // 注册协议正文（P2-B18：键由服务端 GetRegistrationAgreement 给出，注册页要显示）
  "loc.agreement.",
  "loc.ui.startup.",
  "loc.ui.assets.",
  "loc.ui.asset.",
  "loc.ui.orientation.",
  // 选角、建角、顶号；角色行显示的门派、境界、所在地图
  "loc.ui.role.",
  "loc.ui.takeover.",
  "loc.class.",
  "loc.realm.node_",
  "loc.world.map.",
  // 这几屏共用的通用控件
  "loc.ui.common.",
  "loc.ui.confirm.",
  "loc.ui.net.",
  "loc.ui.toast.",
  // 通用错误码与账号、角色类错误码
  "loc.err.unspecified",
  "loc.err.invalid_argument",
  "loc.err.not_implemented",
  "loc.err.version_incompatible",
  "loc.err.internal",
  "loc.err.unavailable",
  "loc.err.maintenance",
  "loc.err.timeout",
  "loc.err.rate_limited",
  "loc.err.permission_denied",
  "loc.err.protocol_violation",
  "loc.err.frame_too_large",
  "loc.err.rate_abuse_disconnected",
  "loc.err.request_id_reused",
  "loc.err.unknown",
  "loc.err.auth_",
  "loc.err.account_",
  "loc.err.character_",
];

const isPrefix = (p: string): boolean => p.endsWith(".") || p.endsWith("_");

export function isFirstScreenKey(key: string): boolean {
  return FIRST_SCREEN_PREFIXES.some((p) => key === p || (isPrefix(p) && key.startsWith(p)));
}
