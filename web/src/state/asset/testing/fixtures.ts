// 测试用资产视图构造器（不进正式构建）。数值都是服务端“下发”的样例，不是客户端算的。
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import {
  AssetCommandResultSchema,
  AssetResult,
  AssetViewSyncSchema,
  ContainerViewSchema,
  ItemInstanceViewSchema,
  PendingMarkSchema,
  StackViewSchema,
  WalletViewSchema,
  type AssetCommandResult,
  type AssetViewSync,
  type ContainerView,
  type ItemInstanceView,
  type PendingMark,
  type StackView,
  type WalletView,
} from "../../../gen/shj/v1/asset_pb";
import { AssetOperation, Binding, ContainerKind, ItemLocation } from "../../../gen/shj/v1/asset_types_pb";
import type { ErrorCode } from "../../../gen/shj/v1/errors_pb";
import type { KnownPayload } from "../../../net";
import { WorldSnapshotSchema } from "../../../gen/shj/v1/world_pb";
import { ALL_VIEW_KINDS } from "../view";

export function container(
  kind: ContainerKind,
  id: string,
  capacity: number,
  itemIds: readonly string[],
  version = 1n,
  equipSlots: readonly string[] = [],
  extra: MessageInitShape<typeof ContainerViewSchema> = {},
): ContainerView {
  const init: MessageInitShape<typeof ContainerViewSchema> = {
    kind,
    containerId: id,
    capacity,
    version,
    slots: itemIds.map((itemId, slot) => ({ slot, itemId, equipSlot: kind === ContainerKind.EQUIPPED ? (equipSlots[slot] ?? `slot_${slot}`) : "" })),
  };
  const base = create(ContainerViewSchema, init);
  const more = create(ContainerViewSchema, extra);
  return { ...base, capacitySources: more.capacitySources, nextExpansion: more.nextExpansion, capacityLimit: more.capacityLimit };
}

export function instance(id: string, over: MessageInitShape<typeof ItemInstanceViewSchema> = {}): ItemInstanceView {
  return create(ItemInstanceViewSchema, {
    instanceId: id,
    templateId: "eq_sword",
    qualityId: "ling",
    nameKey: "cfg.item.eq_sword",
    binding: Binding.UNBOUND,
    location: ItemLocation.BAG,
    version: 1n,
    ...over,
  });
}

export function stack(id: string, amount: bigint, over: MessageInitShape<typeof StackViewSchema> = {}): StackView {
  return create(StackViewSchema, {
    stackId: id,
    templateId: "mat_herb",
    nameKey: "cfg.item.mat_herb",
    amount,
    binding: Binding.CHARACTER,
    location: ItemLocation.BAG,
    version: 1n,
    ...over,
  });
}

export function wallet(currencyId: string, balance: bigint, version = 1n, reserved = 0n): WalletView {
  return create(WalletViewSchema, { currencyId, balance, reserved, version });
}

export function mark(requestId: string, operation: AssetOperation, targetIds: readonly string[]): PendingMark {
  return create(PendingMarkSchema, { requestId, operation, targetIds: [...targetIds], sinceUnixMs: 1000n });
}

/** 整份视图没写 kindsIncluded 时按服务端的保证补成全部种类（proto 注释：full = true 时列表非空）；要测空列表就显式传 []。 */
export function sync(init: MessageInitShape<typeof AssetViewSyncSchema>): AssetViewSync {
  const kindsIncluded = init.kindsIncluded ?? (init.full === true ? [...ALL_VIEW_KINDS] : []);
  return create(AssetViewSyncSchema, { ...init, kindsIncluded });
}

/** 一份完整的初始视图：背包两格（装备与堆叠）、穿戴一件、角色仓库一件、账号仓库空、灵石 1200。 */
export function fullView(): AssetViewSync {
  return sync({
    full: true,
    configHash: "cfg-1",
    containers: [
      container(ContainerKind.BAG, "bag", 30, ["eq-1", "st-1"]),
      container(ContainerKind.EQUIPPED, "equip", 10, ["eq-2"]),
      container(ContainerKind.CHAR_WAREHOUSE, "wh-char", 40, ["eq-3"]),
      container(ContainerKind.ACCOUNT_WAREHOUSE, "wh-acct", 40, []),
    ],
    items: [instance("eq-1"), instance("eq-2", { location: ItemLocation.EQUIPPED }), instance("eq-3", { location: ItemLocation.CHAR_WAREHOUSE })],
    stacks: [stack("st-1", 12n)],
    wallets: [wallet("lingshi", 1200n)],
  });
}

export function result(requestId: string, outcome: AssetResult, over: MessageInitShape<typeof AssetCommandResultSchema> = {}): AssetCommandResult {
  return create(AssetCommandResultSchema, { requestId, operation: AssetOperation.ITEM_DISCARD, result: outcome, ...over });
}

export const resultPayload = (r: AssetCommandResult): KnownPayload => ({ case: "assetCommandResult", value: r });
export const syncPayload = (s: AssetViewSync): KnownPayload => ({ case: "assetViewSync", value: s });

export function rejected(requestId: string, code: ErrorCode): AssetCommandResult {
  return result(requestId, AssetResult.REJECTED, { errorCode: code });
}

/** 进图快照（会话只看负载种类）。 */
export function worldSnapshotPayload(): KnownPayload {
  return { case: "worldSnapshot", value: create(WorldSnapshotSchema, {}) };
}
