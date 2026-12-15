import { describe, expect, it } from "vitest";
import { decodeItemDrag, encodeItemDrag } from "./item-drag";

describe("跨面板拖物品的数据", () => {
  it("编码后能还原", () => {
    expect(decodeItemDrag(encodeItemDrag({ templateId: "pill_hp", category: "consumable" }))).toEqual({ templateId: "pill_hp", category: "consumable" });
  });
  it("损坏、缺字段、未知品类都拒绝", () => {
    expect(decodeItemDrag("")).toBeNull();
    expect(decodeItemDrag("{x")).toBeNull();
    expect(decodeItemDrag("null")).toBeNull();
    expect(decodeItemDrag(JSON.stringify({ templateId: "", category: "consumable" }))).toBeNull();
    expect(decodeItemDrag(JSON.stringify({ templateId: "a", category: "weird" }))).toBeNull();
  });
});
