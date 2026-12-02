import { describe, expect, it } from "vitest";
import { LOGOUT_HASH, logoutRequested, SESSION_ENDED_HASH, sessionEndedRequested } from "./session-ended";

// 世界页被顶号或登录失效后回登录页：带一个标记，账号入口据此在本地结束会话，不再停在选角页（P1-C14 第 16 步）。
describe("会话已在别处结束的标记", () => {
  it("回登录页用的地址带标记，入口能认出", () => {
    expect(SESSION_ENDED_HASH.startsWith("#/")).toBe(true);
    expect(sessionEndedRequested(SESSION_ENDED_HASH)).toBe(true);
  });

  it("普通首页地址没有标记", () => {
    expect(sessionEndedRequested("#/")).toBe(false);
    expect(sessionEndedRequested("")).toBe(false);
    expect(sessionEndedRequested("#/world?debug=1")).toBe(false);
  });
});

// 系统菜单的“切换账号”“退出游戏”（总指挥 2026-12-02）：回登录页前要在服务端注销会话，用另一个标记。
describe("注销的标记", () => {
  it("注销地址带标记，入口能认出；与“会话已在别处结束”区分", () => {
    expect(LOGOUT_HASH.startsWith("#/")).toBe(true);
    expect(logoutRequested(LOGOUT_HASH)).toBe(true);
    expect(sessionEndedRequested(LOGOUT_HASH)).toBe(false);
    expect(logoutRequested(SESSION_ENDED_HASH)).toBe(false);
    expect(logoutRequested("#/")).toBe(false);
  });
});
