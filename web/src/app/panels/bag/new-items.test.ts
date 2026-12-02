import { describe, expect, it } from "vitest";
import { createNewItemTracker } from "./new-items";

// 总指挥裁决（2026-12-02）：“新获得”由客户端本地判定，不加协议。本次登录以来经增量新进背包的实例标“新”，
// 悬停或打开对应品类页签后清除。
describe("新获得（本地判定）", () => {
  it("第一次拿到的整份背包是基准，里面的物品都不算新", () => {
    const t = createNewItemTracker();
    t.observe(["a", "b"]);
    expect(t.isNew("a")).toBe(false);
    expect(t.isNew("b")).toBe(false);
  });

  it("之后新出现的实例标新；已经在的不标", () => {
    const t = createNewItemTracker();
    t.observe(["a"]);
    t.observe(["a", "c"]);
    expect(t.isNew("c")).toBe(true);
    expect(t.isNew("a")).toBe(false);
  });

  it("悬停后清除；清除后再观察不会重新标新", () => {
    const t = createNewItemTracker();
    t.observe(["a"]);
    t.observe(["a", "c"]);
    t.seen("c");
    expect(t.isNew("c")).toBe(false);
    t.observe(["a", "c"]);
    expect(t.isNew("c")).toBe(false);
  });

  it("打开对应品类页签后清除该品类的新物品", () => {
    const t = createNewItemTracker();
    t.observe([]);
    t.observe(["sw", "pill"]);
    t.seenAll(["sw"]);
    expect(t.isNew("sw")).toBe(false);
    expect(t.isNew("pill")).toBe(true);
  });

  it("物品离开背包后不再记着；再次进来算新", () => {
    const t = createNewItemTracker();
    t.observe(["a"]);
    t.observe([]);
    t.observe(["a"]);
    expect(t.isNew("a")).toBe(true);
  });

  it("每次变化都给一个新版本号（界面据此重绘）", () => {
    const t = createNewItemTracker();
    const v0 = t.version();
    t.observe(["a"]);
    t.observe(["a", "b"]);
    const v1 = t.version();
    expect(v1).not.toBe(v0);
    t.seen("b");
    expect(t.version()).not.toBe(v1);
  });
});
