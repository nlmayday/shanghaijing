// 会话已在别处结束（被顶号、登录失效）后回登录页的标记：世界页跳到这个地址，账号入口据此在本地结束会话，
// 不再拿着旧的“已登录”状态停在选角页（P1-C14 第 16 步）。
const KEY = "session";
const VALUE = "ended";

export const SESSION_ENDED_HASH = `#/?${KEY}=${VALUE}`;

export function sessionEndedRequested(hash: string): boolean {
  return new URLSearchParams(hash.split("?")[1] ?? "").get(KEY) === VALUE;
}

const LOGOUT = "logout";

/** 系统菜单的“切换账号”“退出游戏”（总指挥 2026-12-02）：回登录页前在服务端注销会话。 */
export const LOGOUT_HASH = `#/?${KEY}=${LOGOUT}`;

export function logoutRequested(hash: string): boolean {
  return new URLSearchParams(hash.split("?")[1] ?? "").get(KEY) === LOGOUT;
}
