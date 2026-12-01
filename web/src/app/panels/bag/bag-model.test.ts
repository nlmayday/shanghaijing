import { describe, expect, it } from "vitest";
import { filterBag, isFiltering, NO_FILTER, type BagItem } from "./bag-model";

const item = (over: Partial<BagItem> & Pick<BagItem, "instanceId">): BagItem => ({
  name: "物品",
  quality: "fan",
  category: "material",
  count: 1,
  bound: false,
  locked: false,
  ...over,
});

const ITEMS: readonly BagItem[] = [
  item({ instanceId: "a", name: "青锋剑", category: "equipment", quality: "bao" }),
  item({ instanceId: "b", name: "回春丹", category: "consumable", count: 12 }),
  item({ instanceId: "c", name: "妖兽骨", category: "material", count: 40, bound: true }),
  item({ instanceId: "d", name: "青玉佩", category: "equipment", quality: "ling", locked: true }),
];

describe("背包筛选（只筛选服务端下发的视图，不改位置）", () => {
  it("不筛选时原样返回，顺序不变", () => {
    expect(filterBag(ITEMS, NO_FILTER).map((i) => i.instanceId)).toEqual(["a", "b", "c", "d"]);
    expect(isFiltering(NO_FILTER)).toBe(false);
  });

  it("按品类筛选", () => {
    expect(filterBag(ITEMS, { ...NO_FILTER, category: "equipment" }).map((i) => i.instanceId)).toEqual(["a", "d"]);
  });

  it("按名称搜索（忽略首尾空白）", () => {
    expect(filterBag(ITEMS, { ...NO_FILTER, search: " 青 " }).map((i) => i.instanceId)).toEqual(["a", "d"]);
  });

  it("品类与搜索同时生效；都不匹配时为空", () => {
    expect(filterBag(ITEMS, { category: "consumable", search: "青" })).toEqual([]);
    expect(isFiltering({ category: "consumable", search: "青" })).toBe(true);
  });

  it("只有空白的搜索不算筛选", () => {
    expect(isFiltering({ ...NO_FILTER, search: "  " })).toBe(false);
  });
});
