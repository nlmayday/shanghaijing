import { describe, expect, it } from "vitest";
import { filterBag, isFiltering, levelsOf, NO_FILTER, tiersOf, type BagItem } from "./bag-model";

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
  item({ instanceId: "a", name: "青锋剑", category: "equipment", quality: "bao", tier: 1 }),
  item({ instanceId: "b", name: "回春丹", category: "consumable", count: 12 }),
  item({ instanceId: "c", name: "妖兽骨", category: "material", count: 40, bound: true }),
  item({ instanceId: "d", name: "青玉佩", category: "equipment", quality: "ling", locked: true, tier: 2 }),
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

  // P2-C03：按品阶、等级（阶数）、绑定筛选（04_ux/02 UI-BAG-001）；与品类、搜索同时生效。
  it("按品阶筛选", () => {
    expect(filterBag(ITEMS, { ...NO_FILTER, quality: "ling" }).map((i) => i.instanceId)).toEqual(["d"]);
    expect(isFiltering({ ...NO_FILTER, quality: "ling" })).toBe(true);
  });

  it("按阶数筛选：没有阶数的物品不在任何一阶里", () => {
    expect(filterBag(ITEMS, { ...NO_FILTER, tier: 2 }).map((i) => i.instanceId)).toEqual(["d"]);
    expect(isFiltering({ ...NO_FILTER, tier: 1 })).toBe(true);
  });

  it("按绑定筛选：只看绑定、只看未绑定", () => {
    expect(filterBag(ITEMS, { ...NO_FILTER, bound: "bound" }).map((i) => i.instanceId)).toEqual(["c"]);
    expect(filterBag(ITEMS, { ...NO_FILTER, bound: "unbound" }).map((i) => i.instanceId)).toEqual(["a", "b", "d"]);
    expect(isFiltering({ ...NO_FILTER, bound: "bound" })).toBe(true);
  });

  it("几项同时生效", () => {
    expect(filterBag(ITEMS, { ...NO_FILTER, category: "equipment", quality: "bao", bound: "unbound" }).map((i) => i.instanceId)).toEqual(["a"]);
    expect(filterBag(ITEMS, { ...NO_FILTER, category: "equipment", quality: "bao", bound: "bound" })).toEqual([]);
  });

  it("阶数选项取背包里实际有的阶，从小到大", () => {
    expect(tiersOf(ITEMS)).toEqual([1, 2]);
  });
});

// ISS-357 总指挥裁定（2026-12-27）：“等级”按穿戴所需境界节点（ItemInstanceView.required_realm_node）筛，显示成境界名；
// 快捷开关“只看能穿的”（所需节点不高于当前节点）；装备的阶数取 realm_tier，从此参与阶数筛选。
describe("等级与只看能穿的", () => {
  const GEAR: readonly BagItem[] = [
    item({ instanceId: "w1", category: "equipment", requiredNode: 1, tier: 1 }),
    item({ instanceId: "w4", category: "equipment", requiredNode: 4, tier: 1 }),
    item({ instanceId: "w9", category: "equipment", requiredNode: 9, tier: 2 }),
    item({ instanceId: "pill", category: "consumable" }),
  ];

  it("等级选项：背包里实际有的所需节点，从小到大", () => {
    expect(levelsOf(GEAR)).toEqual([1, 4, 9]);
  });

  it("按所需节点筛，不带节点的物品不出现", () => {
    expect(filterBag(GEAR, { ...NO_FILTER, level: 4 }).map((i) => i.instanceId)).toEqual(["w4"]);
    expect(isFiltering({ ...NO_FILTER, level: 4 })).toBe(true);
  });

  it("只看能穿的：所需节点不高于当前节点的装备；非装备不出现", () => {
    expect(filterBag(GEAR, { ...NO_FILTER, wearableOnly: true }, 4).map((i) => i.instanceId)).toEqual(["w1", "w4"]);
    expect(isFiltering({ ...NO_FILTER, wearableOnly: true })).toBe(true);
  });

  it("装备按 realm_tier 参与阶数筛选", () => {
    expect(filterBag(GEAR, { ...NO_FILTER, tier: 2 }).map((i) => i.instanceId)).toEqual(["w9"]);
  });
});
