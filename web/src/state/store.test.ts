import { describe, expect, it, vi } from "vitest";
import { createAuthoritativeStore } from "./store";

interface Pos {
  readonly x: number;
  readonly y: number;
}

describe("状态容器：服务端快照与本地预测分开保存", () => {
  it("开始时没有快照", () => {
    const store = createAuthoritativeStore<Pos, Pos>();
    expect(store.get().server).toBeNull();
    expect(store.get().predictions.size).toBe(0);
  });

  it("按修订号接收服务端快照，旧快照被忽略", () => {
    const store = createAuthoritativeStore<Pos, Pos>();
    expect(store.applyServer({ x: 1, y: 1 }, 5)).toBe(true);
    expect(store.applyServer({ x: 0, y: 0 }, 4)).toBe(false);
    expect(store.applyServer({ x: 9, y: 9 }, 5)).toBe(false);
    expect(store.get().server).toEqual({ value: { x: 1, y: 1 }, revision: 5 });
  });

  it("本地预测带明确标注，不覆盖服务端快照", () => {
    const store = createAuthoritativeStore<Pos, Pos>();
    store.applyServer({ x: 1, y: 1 }, 1);
    store.predict("move", { x: 2, y: 1 }, 1000);
    const p = store.get().predictions.get("move");
    expect(p).toEqual({ value: { x: 2, y: 1 }, source: "local-prediction", basedOnRevision: 1, createdAtMs: 1000 });
    expect(store.get().server?.value).toEqual({ x: 1, y: 1 });
  });

  it("服务端快照到达时清掉基于更旧修订的预测", () => {
    const store = createAuthoritativeStore<Pos, Pos>();
    store.applyServer({ x: 1, y: 1 }, 1);
    store.predict("a", { x: 2, y: 1 }, 0);
    store.applyServer({ x: 3, y: 1 }, 2);
    store.predict("b", { x: 4, y: 1 }, 0);
    store.applyServer({ x: 3, y: 1 }, 2); // 同修订重复：忽略，不影响 b
    expect([...store.get().predictions.keys()]).toEqual(["b"]);
  });

  it("状态对象不可变：每次变化产生新对象，旧引用不变", () => {
    const store = createAuthoritativeStore<Pos, Pos>();
    const before = store.get();
    store.applyServer({ x: 1, y: 1 }, 1);
    expect(store.get()).not.toBe(before);
    expect(before.server).toBeNull();
    expect(Object.isFrozen(store.get())).toBe(true);
  });

  it("订阅与退订；没有变化不通知", () => {
    const store = createAuthoritativeStore<Pos, Pos>();
    const fn = vi.fn();
    const off = store.subscribe(fn);
    store.applyServer({ x: 1, y: 1 }, 1);
    store.applyServer({ x: 1, y: 1 }, 1);
    store.dropPrediction("none");
    off();
    store.applyServer({ x: 2, y: 2 }, 2);
    expect(fn).toHaveBeenCalledTimes(1);
  });
});
