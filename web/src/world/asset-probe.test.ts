import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { ItemInstanceViewSchema, StackViewSchema } from "../gen/shj/v1/asset_pb";
import { ItemLocation } from "../gen/shj/v1/asset_types_pb";
import { EMPTY_ASSETS } from "../state/asset/view";
import { holdingsOf } from "./asset-probe";

// P2-C16：重复点击 100 次只产生一个结果的 e2e 要按服务端视图核对持有物（买到几件、卖掉几件、穿上没有）。
describe("资产探针：持有物摘要", () => {
  it("实例与堆叠各一行：模板、位置、数量（实例数量记 1），按 ID 排序", () => {
    const items = new Map([["i2", create(ItemInstanceViewSchema, { instanceId: "i2", templateId: "wpn_a", location: ItemLocation.EQUIPPED })]]);
    const stacks = new Map([["s1", create(StackViewSchema, { stackId: "s1", templateId: "pot_hp", amount: 5n, location: ItemLocation.BAG })]]);
    expect(holdingsOf({ ...EMPTY_ASSETS, items, stacks })).toEqual([
      { id: "i2", templateId: "wpn_a", location: "EQUIPPED", amount: 1 },
      { id: "s1", templateId: "pot_hp", location: "BAG", amount: 5 },
    ]);
  });
});
