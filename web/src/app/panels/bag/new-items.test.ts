import { describe, expect, it } from "vitest";
import { createNewItemMark, createNewItemTracker, type NewItemEntry, type NewItemStorage } from "./new-items";

/** 堆叠（不带获得时间，按本次登录以来的增量判定）。 */
const st = (ids: readonly string[]): NewItemEntry[] => ids.map((id) => ({ id, acquiredAtMs: null }));
/** 实例（带服务端获得时间）。 */
const inst = (pairs: readonly (readonly [string, number])[]): NewItemEntry[] => pairs.map(([id, acquiredAtMs]) => ({ id, acquiredAtMs }));

// 总指挥裁决（2026-12-02）：“新获得”由客户端本地判定，不加协议。本次登录以来经增量新进背包的实例标“新”，
// 悬停或打开对应品类页签后清除。
describe("新获得：堆叠按本次登录以来的增量（StackView 不带获得时间）", () => {
  it("第一次拿到的整份背包是基准，里面的物品都不算新", () => {
    const t = createNewItemTracker();
    t.observe(st(["a", "b"]));
    expect(t.isNew("a")).toBe(false);
    expect(t.isNew("b")).toBe(false);
  });

  it("之后新出现的实例标新；已经在的不标", () => {
    const t = createNewItemTracker();
    t.observe(st(["a"]));
    t.observe(st(["a", "c"]));
    expect(t.isNew("c")).toBe(true);
    expect(t.isNew("a")).toBe(false);
  });

  it("悬停后清除；清除后再观察不会重新标新", () => {
    const t = createNewItemTracker();
    t.observe(st(["a"]));
    t.observe(st(["a", "c"]));
    t.seen("c");
    expect(t.isNew("c")).toBe(false);
    t.observe(st(["a", "c"]));
    expect(t.isNew("c")).toBe(false);
  });

  it("打开对应品类页签后清除该品类的新物品", () => {
    const t = createNewItemTracker();
    t.observe(st([]));
    t.observe(st(["sw", "pill"]));
    t.seenAll(["sw"]);
    expect(t.isNew("sw")).toBe(false);
    expect(t.isNew("pill")).toBe(true);
  });

  it("物品离开背包后不再记着；再次进来算新", () => {
    const t = createNewItemTracker();
    t.observe(st(["a"]));
    t.observe(st([]));
    t.observe(st(["a"]));
    expect(t.isNew("a")).toBe(true);
  });

  it("每次变化都给一个新版本号（界面据此重绘）", () => {
    const t = createNewItemTracker();
    const v0 = t.version();
    t.observe(st(["a"]));
    t.observe(st(["a", "b"]));
    const v1 = t.version();
    expect(v1).not.toBe(v0);
    t.seen("b");
    expect(t.version()).not.toBe(v1);
  });
});

// P2-S07i（合同 2026-12-29）：实例的“新获得”＝服务端获得时间晚于本机记的上次打开背包时刻；0＝未知，不算新。
describe("新获得：实例按服务端获得时间", () => {
  it("获得时间晚于记录时刻的标新，早于或等于的不标；0 不标", () => {
    const t = createNewItemTracker(1000);
    t.observe(inst([["old", 900], ["edge", 1000], ["new", 1001], ["unknown", 0]]));
    expect(["old", "edge", "new", "unknown"].map((id) => t.isNew(id))).toEqual([false, false, true, false]);
  });
  it("没有记录（第一次打开）时以当前背包最晚的获得时间为基准：一开始都不标，之后进来的标", () => {
    const t = createNewItemTracker(null);
    t.observe(inst([["a", 500], ["b", 700]]));
    expect(t.isNew("a") || t.isNew("b")).toBe(false);
    t.observe(inst([["a", 500], ["b", 700], ["c", 800]]));
    expect(t.isNew("c")).toBe(true);
  });
  it("悬停清除后不再标新；关背包时要存的时刻是见过的最晚获得时间（不用本机时钟）", () => {
    const t = createNewItemTracker(1000);
    t.observe(inst([["n", 1500]]));
    t.seen("n");
    t.observe(inst([["n", 1500]]));
    expect(t.isNew("n")).toBe(false);
    expect(t.mark()).toBe(1500);
  });
  it("没有更晚的物品时，要存的时刻保持原记录", () => {
    const t = createNewItemTracker(1000);
    t.observe(inst([["o", 900]]));
    expect(t.mark()).toBe(1000);
  });
});

describe("新获得的本机记录（按角色）", () => {
  const memory = (): NewItemStorage & { data: Map<string, string> } => {
    const data = new Map<string, string>();
    return { data, getItem: (k) => data.get(k) ?? null, setItem: (k, v) => void data.set(k, v) };
  };
  it("按角色分开存取；没有记录、内容损坏或没有角色 ID 时当作没有", () => {
    const s = memory();
    createNewItemMark(s, "c1").save(1234);
    expect(createNewItemMark(s, "c1").load()).toBe(1234);
    expect(createNewItemMark(s, "c2").load()).toBeNull();
    s.data.set("shj.bag.new_since.c3", "garbage");
    expect(createNewItemMark(s, "c3").load()).toBeNull();
    createNewItemMark(s, "").save(99);
    expect(createNewItemMark(s, "").load()).toBeNull();
  });
  it("存储不可用或写入抛错时不影响界面", () => {
    const broken: NewItemStorage = { getItem: () => { throw new Error("x"); }, setItem: () => { throw new Error("x"); } };
    expect(createNewItemMark(broken, "c1").load()).toBeNull();
    expect(() => createNewItemMark(broken, "c1").save(1)).not.toThrow();
    expect(createNewItemMark(null, "c1").load()).toBeNull();
  });
});
