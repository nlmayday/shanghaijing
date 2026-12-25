import { describe, expect, it } from "vitest";
import type { BagItem } from "../app/panels/bag/bag-model";
import { createLocalHotbarStore, emptyLayout, withItemAt, type HotbarStore } from "../app/panels/hud/hotbar-layout";
import { hotbarCells, stackToUse, updateLayout } from "./hud-hotbar";

const stackOf = (id: string, templateId: string, count: number, extra: Partial<BagItem> = {}): BagItem => ({
  instanceId: id,
  name: `名${templateId}`,
  quality: "fan",
  category: "consumable",
  templateId,
  count,
  bound: false,
  locked: false,
  ...extra,
});

const layout = withItemAt(withItemAt(emptyLayout(), "4", "pill"), "Q", "gone");
const nameOf = (id: string): string => `兜底${id}`;

describe("快捷栏格子数据", () => {
  it("数量是同模板各堆叠之和，名字取自背包", () => {
    const cells = hotbarCells(layout, [stackOf("a", "pill", 3), stackOf("b", "pill", 5), stackOf("c", "other", 9)], new Map(), nameOf);
    expect(cells.get("4")).toMatchObject({ templateId: "pill", name: "名pill", count: 8, pending: false });
  });

  it("数量为 0：格子保留，名字与图标取自记忆，没有记忆时用兜底名；再获得后恢复", () => {
    const known = new Map([["pill", { name: "记住的名", iconId: undefined }]]);
    const none = hotbarCells(layout, [], known, nameOf);
    expect(none.get("4")).toMatchObject({ count: 0, name: "记住的名" });
    expect(none.get("Q")).toMatchObject({ count: 0, name: "兜底gone" });
    const back = hotbarCells(layout, [stackOf("a", "pill", 2)], known, nameOf);
    expect(back.get("4")).toMatchObject({ count: 2, name: "名pill" });
  });

  it("冷却取同模板堆叠上的服务端冷却", () => {
    const cd = { leftMs: 3000, totalMs: 5000 };
    const cells = hotbarCells(layout, [stackOf("a", "pill", 2, { cooldownGroup: "CONSUMABLE", cooldown: cd })], new Map(), nameOf);
    expect(cells.get("4")?.cooldown).toEqual(cd);
  });

  it("同模板任一堆叠有进行中的命令时为 pending", () => {
    const some = hotbarCells(layout, [stackOf("a", "pill", 2, { pending: true }), stackOf("b", "pill", 1)], new Map(), nameOf);
    expect(some.get("4")?.pending).toBe(true);
    expect(hotbarCells(layout, [stackOf("a", "pill", 2)], new Map(), nameOf).get("4")?.pending).toBe(false);
  });

  it("只显示物品格，技能条目不进来", () => {
    const l = { ...emptyLayout(), slots: [{ bar: 0, slot: 5, entry: { kind: "skill", skillId: "s" } as const }] };
    expect(hotbarCells(l, [], new Map(), nameOf).size).toBe(0);
  });
});

// 用掉最后一个后格子为 0，冷却照样显示（记住的冷却组），再拿到同一物品时知道还要等多久（总指挥 2026-12-26）。
describe("数量为 0 时的冷却", () => {
  it("背包里没有了：按记住的冷却组取冷却；没有记住冷却组时不显示", () => {
    const known = new Map([["pill", { name: "记住的名", iconId: undefined, cooldownGroup: "CONSUMABLE" }]]);
    const cd = { leftMs: 9000, totalMs: 15_000 };
    const cooldownOf = (g: string) => (g === "CONSUMABLE" ? cd : undefined);
    expect(hotbarCells(layout, [], known, nameOf, cooldownOf).get("4")?.cooldown).toEqual(cd);
    expect(hotbarCells(layout, [], known, nameOf, cooldownOf).get("Q")?.cooldown).toBeUndefined();
  });
});

describe("选哪一堆来用", () => {
  it("取第一堆数量大于 0 的消耗品", () => {
    expect(stackToUse([stackOf("a", "pill", 0), stackOf("b", "pill", 1), stackOf("c", "pill", 4)], "pill")).toBe("b");
  });
  it("同模板有堆叠正在等结果时不发", () => {
    expect(stackToUse([stackOf("a", "pill", 2, { pending: true }), stackOf("b", "pill", 1)], "pill")).toBeNull();
  });
  it("没有可用堆叠、或冷却中时不发", () => {
    expect(stackToUse([], "pill")).toBeNull();
    expect(stackToUse([stackOf("a", "pill", 2, { pending: true })], "pill")).toBeNull();
    expect(stackToUse([stackOf("a", "pill", 2, { cooldown: { leftMs: 100, totalMs: 500 } })], "pill")).toBeNull();
  });
  it("不是消耗品（同模板 ID 的材料）不会被用", () => {
    expect(stackToUse([stackOf("a", "pill", 2, { category: "material" })], "pill")).toBeNull();
  });
});

describe("改布局并保存", () => {
  it("基于当前版本保存，版本加一", () => {
    const store = createLocalHotbarStore(null, "r");
    expect(updateLayout(store, (l) => withItemAt(l, "4", "pill"))).toBe("ok");
    expect(store.load()).toMatchObject({ version: 1 });
  });
  it("版本过期（别处已改）时用最新布局重做一次", () => {
    const inner = createLocalHotbarStore(null, "r");
    inner.save(withItemAt(inner.load(), "5", "other"), 0);
    let first = true;
    const store: HotbarStore = {
      ...inner,
      // 第一次读到的是旧版本：模拟读与写之间被别处改过。
      load: () => (first ? ((first = false), emptyLayout()) : inner.load()),
    };
    expect(updateLayout(store, (l) => withItemAt(l, "4", "pill"))).toBe("ok");
    expect(inner.load().slots).toHaveLength(2);
  });
});
