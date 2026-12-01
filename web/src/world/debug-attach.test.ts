// @vitest-environment jsdom
import { describe, expect, it } from "vitest";
import { createDefaultWorldStore } from "../state/world";
import { attachDebugProbe } from "./debug-attach";
import type { WorldFeed } from "./feed";

function feed(): WorldFeed {
  return {
    store: createDefaultWorldStore(),
    simulated: true,
    sendIntent: () => "",
    subscribeDownlink: () => () => undefined,
    correctionThresholdMm: () => null,
    pathMaxPoints: () => 0,
    netStatus: () => "simulated",
    dispose: () => undefined,
  };
}

// 开发模式 StrictMode 下同一世界页会先后建两个会话：先建的晚摘时不能把后建的调试对象一起摘掉。
describe("调试对象挂载（P1-C14）", () => {
  it("后挂的在用；先挂的摘下时，后挂的仍在", () => {
    const offA = attachDebugProbe(feed());
    const offB = attachDebugProbe(feed());
    const b = window.__shjDebug;
    offA();
    expect(window.__shjDebug).toBe(b);
    offB();
    expect(window.__shjDebug).toBeUndefined();
  });

  it("后挂的先摘：退回仍在的那个", () => {
    const offA = attachDebugProbe(feed());
    const a = window.__shjDebug;
    const offB = attachDebugProbe(feed());
    offB();
    expect(window.__shjDebug).toBe(a);
    offA();
    expect(window.__shjDebug).toBeUndefined();
  });
});
