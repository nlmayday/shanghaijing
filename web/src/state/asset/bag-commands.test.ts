// 背包内的物品命令（P2-C03“移动、拆分、合并、整理、锁定、使用、丢弃各走一条资产命令”；后端 B05 第一、二批）。
// 只写意图、对象与客户端看到的版本；结果（交换、超出单格上限的部分留在源堆叠、解锁冷却等）由服务端判定。
import { describe, expect, it } from "vitest";
import { AssetOperation, ContainerKind } from "../../gen/shj/v1/asset_types_pb";
import { discardSpec, lockSpec, mergeSpec, moveSpec, splitSpec, unlockSpec, useSpec } from "./bag-commands";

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

const item = { itemId: "st-1", version: 4n };

describe("背包物品命令", () => {
  it("移动：目标容器与格位，带物品版本；目标格有物品由服务端交换", () => {
    const c = built(moveSpec(item, ContainerKind.BAG, 7));
    expect(c.operation).toBe(AssetOperation.ITEM_MOVE);
    expect(c.targetIds).toEqual(["st-1"]);
    expect(c.expectedVersions.map((v) => [v.targetId, v.version])).toEqual([["st-1", 4n]]);
    expect(c.body.case).toBe("itemMove");
    expect(c.body.value).toMatchObject({ itemId: "st-1", toContainer: ContainerKind.BAG, toSlot: 7 });
  });

  it("拆分：数量与目标空格", () => {
    const c = built(splitSpec(item, 3n, ContainerKind.BAG, 12));
    expect(c.operation).toBe(AssetOperation.STACK_SPLIT);
    expect(c.body.case).toBe("stackSplit");
    expect(c.body.value).toMatchObject({ stackId: "st-1", amount: 3n, toContainer: ContainerKind.BAG, toSlot: 12 });
    expect(c.expectedVersions[0]?.version).toBe(4n);
  });

  it("合并：源与目标两个堆叠都是对象、都带版本", () => {
    const c = built(mergeSpec(item, { itemId: "st-2", version: 9n }));
    expect(c.operation).toBe(AssetOperation.STACK_MERGE);
    expect(c.targetIds).toEqual(["st-1", "st-2"]);
    expect(c.expectedVersions.map((v) => [v.targetId, v.version])).toEqual([["st-1", 4n], ["st-2", 9n]]);
    expect(c.body.value).toMatchObject({ fromStackId: "st-1", intoStackId: "st-2" });
  });

  it("锁定与解锁", () => {
    expect(built(lockSpec(item))).toMatchObject({ operation: AssetOperation.ITEM_LOCK, body: { case: "itemLock", value: { itemId: "st-1" } } });
    expect(built(unlockSpec(item))).toMatchObject({ operation: AssetOperation.ITEM_UNLOCK, body: { case: "itemUnlock", value: { itemId: "st-1" } } });
  });

  it("使用与丢弃写数量（丢弃 0 表示整件，由调用方给）", () => {
    expect(built(useSpec(item, 1n))).toMatchObject({ operation: AssetOperation.ITEM_USE, body: { case: "itemUse", value: { itemId: "st-1", amount: 1n } } });
    expect(built(discardSpec(item, 0n))).toMatchObject({ operation: AssetOperation.ITEM_DISCARD, body: { case: "itemDiscard", value: { itemId: "st-1", amount: 0n } } });
  });

  it("同一物品的不同操作按钮键不同；同一操作不同物品也不同", () => {
    const keys = [moveSpec(item, ContainerKind.BAG, 1), splitSpec(item, 1n, ContainerKind.BAG, 2), mergeSpec(item, { itemId: "st-2", version: 1n }), lockSpec(item), unlockSpec(item), useSpec(item, 1n), discardSpec(item, 1n)].map((s) => s.key);
    expect(new Set(keys).size).toBe(keys.length);
    expect(lockSpec(item).key).not.toBe(lockSpec({ itemId: "st-9", version: 1n }).key);
  });
});
