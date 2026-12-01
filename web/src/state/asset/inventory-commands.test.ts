import { describe, expect, it } from "vitest";
import { AssetOperation, ContainerKind } from "../../gen/shj/v1/asset_types_pb";
import { depositSpec, equipSpec, sortSpec, unequipSpec, withdrawSpec } from "./inventory-commands";

const ctx = { requestId: "r-1", configHash: "cfg-1", clientBuild: "test" };

interface Built {
  operation: AssetOperation;
  targetIds: string[];
  expectedVersions: { targetId: string; version: bigint }[];
  body: { case?: string; value?: Record<string, unknown> };
}

function built(spec: { build: (c: typeof ctx) => { case: string; value?: unknown } }): Built {
  const p = spec.build(ctx);
  if (p.case !== "assetCommand") throw new Error("not an asset command");
  return p.value as Built;
}

describe("穿戴与卸下命令", () => {
  it("穿戴：命令体写实例与穿戴位，带实例的期望版本，目标为该实例", () => {
    const c = built(equipSpec("eq-1", "weapon", 7n));
    expect(c.operation).toBe(AssetOperation.ITEM_EQUIP);
    expect(c.targetIds).toEqual(["eq-1"]);
    expect(c.expectedVersions.map((v) => [v.targetId, v.version])).toEqual([["eq-1", 7n]]);
    expect(c.body.case).toBe("itemEquip");
    expect(c.body.value).toMatchObject({ instanceId: "eq-1", equipSlot: "weapon" });
  });
  it("卸下：命令体写穿戴位，目标为被卸下的实例，不指定背包格", () => {
    const c = built(unequipSpec("weapon", "eq-2", 3n));
    expect(c.operation).toBe(AssetOperation.ITEM_UNEQUIP);
    expect(c.targetIds).toEqual(["eq-2"]);
    expect(c.body.case).toBe("itemUnequip");
    expect(c.body.value).toMatchObject({ equipSlot: "weapon" });
    expect(c.expectedVersions[0]?.version).toBe(3n);
  });
  it("按钮键按对象区分", () => {
    expect(equipSpec("a", "weapon", 1n).key).not.toBe(equipSpec("b", "weapon", 1n).key);
  });
});

describe("仓库命令", () => {
  const npc = 9n;
  it("存入：仓库种类、物品与数量、NPC；期望版本取物品版本", () => {
    const c = built(depositSpec(ContainerKind.CHAR_WAREHOUSE, { itemId: "st-1", amount: 12n, version: 4n }, npc));
    expect(c.operation).toBe(AssetOperation.WAREHOUSE_DEPOSIT);
    expect(c.targetIds).toEqual(["st-1"]);
    expect(c.body.case).toBe("warehouseDeposit");
    expect(c.body.value).toMatchObject({ warehouse: ContainerKind.CHAR_WAREHOUSE, npcEntityId: 9n });
    expect((c.body.value?.items as { itemId: string; amount: bigint }[])[0]).toMatchObject({ itemId: "st-1", amount: 12n });
    expect(c.expectedVersions.map((v) => [v.targetId, v.version])).toEqual([["st-1", 4n]]);
  });
  it("取出", () => {
    const c = built(withdrawSpec(ContainerKind.ACCOUNT_WAREHOUSE, { itemId: "eq-3", amount: 1n, version: 2n }, npc));
    expect(c.operation).toBe(AssetOperation.WAREHOUSE_WITHDRAW);
    expect(c.body.case).toBe("warehouseWithdraw");
  });
  it("整理：容器期望版本，目标为容器 ID", () => {
    const c = built(sortSpec(ContainerKind.CHAR_WAREHOUSE, "wh-char", 5n));
    expect(c.operation).toBe(AssetOperation.CONTAINER_SORT);
    expect(c.targetIds).toEqual(["wh-char"]);
    expect(c.expectedVersions.map((v) => [v.targetId, v.version])).toEqual([["wh-char", 5n]]);
    expect(c.body.case).toBe("containerSort");
  });
});
