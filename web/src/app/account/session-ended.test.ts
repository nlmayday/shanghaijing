import { describe, expect, it } from "vitest";
import { SESSION_ENDED_HASH, sessionEndedRequested } from "./session-ended";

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
