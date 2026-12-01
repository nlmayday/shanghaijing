// 背包、仓库与穿戴的资产命令描述（P2-C04、C05）：只写意图与客户端看到的版本（服务端视图里的 version 原值）。
import { create } from "@bufbuild/protobuf";
import { ExpectedVersionSchema, type ExpectedVersion } from "../../gen/shj/v1/asset_pb";
import {
  ContainerSortSchema,
  ItemEquipSchema,
  ItemUnequipSchema,
  PendingClaimTakeSchema,
  WarehouseDepositSchema,
  WarehouseWithdrawSchema,
} from "../../gen/shj/v1/asset_commands_pb";
import { AssetOperation, ItemAmountSchema, type ContainerKind, type ItemAmount } from "../../gen/shj/v1/asset_types_pb";
import { assetCommandSpec, type AssetCommandSpec } from "./command";

export interface ItemRef {
  readonly itemId: string;
  /** 堆叠的数量；装备实例填 1。 */
  readonly amount: bigint;
  readonly version: bigint;
}

const expected = (targetId: string, version: bigint): ExpectedVersion => create(ExpectedVersionSchema, { targetId, version });
const amounts = (item: ItemRef): ItemAmount[] => [create(ItemAmountSchema, { itemId: item.itemId, amount: item.amount })];

export function equipSpec(instanceId: string, equipSlot: string, version: bigint): AssetCommandSpec {
  const body = { case: "itemEquip", value: create(ItemEquipSchema, { instanceId, equipSlot }) } as const;
  return assetCommandSpec(`equip:${instanceId}`, AssetOperation.ITEM_EQUIP, [instanceId], body, [expected(instanceId, version)]);
}

export function unequipSpec(equipSlot: string, instanceId: string, version: bigint): AssetCommandSpec {
  const body = { case: "itemUnequip", value: create(ItemUnequipSchema, { equipSlot }) } as const;
  return assetCommandSpec(`unequip:${equipSlot}`, AssetOperation.ITEM_UNEQUIP, [instanceId], body, [expected(instanceId, version)]);
}

export function depositSpec(warehouse: ContainerKind, item: ItemRef, npcEntityId: bigint): AssetCommandSpec {
  const body = { case: "warehouseDeposit", value: create(WarehouseDepositSchema, { warehouse, items: amounts(item), npcEntityId }) } as const;
  return assetCommandSpec(`wh-deposit:${item.itemId}`, AssetOperation.WAREHOUSE_DEPOSIT, [item.itemId], body, [expected(item.itemId, item.version)]);
}

export function withdrawSpec(warehouse: ContainerKind, item: ItemRef, npcEntityId: bigint): AssetCommandSpec {
  const body = { case: "warehouseWithdraw", value: create(WarehouseWithdrawSchema, { warehouse, items: amounts(item), npcEntityId }) } as const;
  return assetCommandSpec(`wh-withdraw:${item.itemId}`, AssetOperation.WAREHOUSE_WITHDRAW, [item.itemId], body, [expected(item.itemId, item.version)]);
}

export function sortSpec(container: ContainerKind, containerId: string, version: bigint): AssetCommandSpec {
  const body = { case: "containerSort", value: create(ContainerSortSchema, { container }) } as const;
  return assetCommandSpec(`sort:${containerId}`, AssetOperation.CONTAINER_SORT, [containerId], body, [expected(containerId, version)]);
}

/** 领取奖励暂存；条目 ID 为空表示全部领取（服务端：空格不足的条目保持未领取）。 */
export function claimSpec(pendingClaimIds: readonly string[]): AssetCommandSpec {
  const body = { case: "pendingClaimTake", value: create(PendingClaimTakeSchema, { pendingClaimIds: [...pendingClaimIds] }) } as const;
  return assetCommandSpec(`claim:${pendingClaimIds.length === 0 ? "all" : pendingClaimIds.join(",")}`, AssetOperation.PENDING_CLAIM_TAKE, pendingClaimIds, body);
}
