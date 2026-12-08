// 背包内的物品命令（P2-C03）：移动、拆分、合并、锁定、解锁、使用、丢弃。整理见 inventory-commands.ts 的 sortSpec。
// 只写意图、对象与客户端看到的版本；交换、超出单格上限留在源堆叠、解锁冷却、锁定物不能丢弃等都由服务端判定。
import { create } from "@bufbuild/protobuf";
import { ExpectedVersionSchema, type ExpectedVersion } from "../../gen/shj/v1/asset_pb";
import { ItemDiscardSchema, ItemLockSchema, ItemMoveSchema, ItemUnlockSchema, ItemUseSchema, StackMergeSchema, StackSplitSchema } from "../../gen/shj/v1/asset_commands_pb";
import { AssetOperation, type ContainerKind } from "../../gen/shj/v1/asset_types_pb";
import { assetCommandSpec, type AssetCommandSpec } from "./command";

/** 物品（装备实例或堆叠）与客户端看到的版本（服务端视图里的 version 原值）。 */
export interface BagItemRef {
  readonly itemId: string;
  readonly version: bigint;
}

const expected = (i: BagItemRef): ExpectedVersion => create(ExpectedVersionSchema, { targetId: i.itemId, version: i.version });

export function moveSpec(item: BagItemRef, toContainer: ContainerKind, toSlot: number): AssetCommandSpec {
  const body = { case: "itemMove", value: create(ItemMoveSchema, { itemId: item.itemId, toContainer, toSlot }) } as const;
  return assetCommandSpec(`move:${item.itemId}`, AssetOperation.ITEM_MOVE, [item.itemId], body, [expected(item)]);
}

export function splitSpec(item: BagItemRef, amount: bigint, toContainer: ContainerKind, toSlot: number): AssetCommandSpec {
  const body = { case: "stackSplit", value: create(StackSplitSchema, { stackId: item.itemId, amount, toContainer, toSlot }) } as const;
  return assetCommandSpec(`split:${item.itemId}`, AssetOperation.STACK_SPLIT, [item.itemId], body, [expected(item)]);
}

export function mergeSpec(from: BagItemRef, into: BagItemRef): AssetCommandSpec {
  const body = { case: "stackMerge", value: create(StackMergeSchema, { fromStackId: from.itemId, intoStackId: into.itemId }) } as const;
  return assetCommandSpec(`merge:${from.itemId}`, AssetOperation.STACK_MERGE, [from.itemId, into.itemId], body, [expected(from), expected(into)]);
}

export function lockSpec(item: BagItemRef): AssetCommandSpec {
  const body = { case: "itemLock", value: create(ItemLockSchema, { itemId: item.itemId }) } as const;
  return assetCommandSpec(`lock:${item.itemId}`, AssetOperation.ITEM_LOCK, [item.itemId], body, [expected(item)]);
}

export function unlockSpec(item: BagItemRef): AssetCommandSpec {
  const body = { case: "itemUnlock", value: create(ItemUnlockSchema, { itemId: item.itemId }) } as const;
  return assetCommandSpec(`unlock:${item.itemId}`, AssetOperation.ITEM_UNLOCK, [item.itemId], body, [expected(item)]);
}

/** 使用消耗品；amount 0 由服务端按 1 处理。 */
export function useSpec(item: BagItemRef, amount: bigint): AssetCommandSpec {
  const body = { case: "itemUse", value: create(ItemUseSchema, { itemId: item.itemId, amount }) } as const;
  return assetCommandSpec(`use:${item.itemId}`, AssetOperation.ITEM_USE, [item.itemId], body, [expected(item)]);
}

/** 丢弃；amount 0 表示整件（整堆）。 */
export function discardSpec(item: BagItemRef, amount: bigint): AssetCommandSpec {
  const body = { case: "itemDiscard", value: create(ItemDiscardSchema, { itemId: item.itemId, amount }) } as const;
  return assetCommandSpec(`discard:${item.itemId}`, AssetOperation.ITEM_DISCARD, [item.itemId], body, [expected(item)]);
}
