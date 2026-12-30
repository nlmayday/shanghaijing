import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { ItemInstanceViewSchema, StackViewSchema } from "../gen/shj/v1/asset_pb";
import { ItemLocation } from "../gen/shj/v1/asset_types_pb";
import { EMPTY_ASSETS } from "../state/asset/view";
import { discardSpecFor, holdingsOf } from "./asset-probe";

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

// P2-C16：GM 步骤每次开跑前把测试号背包清回起点，走正式的丢弃命令（总指挥 2026-12-31：不直接改库）。
describe("资产探针：丢弃背包里的一件", () => {
  const items = new Map([
    ["i1", create(ItemInstanceViewSchema, { instanceId: "i1", templateId: "eq_a", location: ItemLocation.BAG, version: 3n })],
    ["i2", create(ItemInstanceViewSchema, { instanceId: "i2", templateId: "eq_b", location: ItemLocation.EQUIPPED, version: 1n })],
  ]);
  const stacks = new Map([["s1", create(StackViewSchema, { stackId: "s1", templateId: "pot_hp", amount: 7n, location: ItemLocation.BAG, version: 5n })]]);
  const assets = { ...EMPTY_ASSETS, items, stacks };
  const body = (id: string): unknown => {
    const spec = discardSpecFor(assets, id);
    return spec === null ? null : spec.build({ requestId: "r", configHash: "", clientBuild: "" });
  };

  it("装备实例丢弃数量填 0，带期望版本", () => {
    expect(body("i1")).toMatchObject({ case: "assetCommand", value: { body: { case: "itemDiscard", value: { itemId: "i1", amount: 0n } }, expectedVersions: [{ targetId: "i1", version: 3n }] } });
  });

  it("堆叠整堆丢弃", () => {
    expect(body("s1")).toMatchObject({ value: { body: { case: "itemDiscard", value: { itemId: "s1", amount: 7n } } } });
  });

  it("不在背包里的（穿戴中）或不存在的不发", () => {
    expect(discardSpecFor(assets, "i2")).toBeNull();
    expect(discardSpecFor(assets, "nope")).toBeNull();
  });
});
