// 资产视图（P2-C01，asset.proto 的 AssetViewSync）：只保存服务端下发的容器、实例、堆叠、钱包与待处理标记。
// 应用快照与增量是唯一的写入口，且只接受服务端消息；不在客户端改余额或物品位置（05_technology/02 §1.1）。
// 每次应用返回新对象，旧状态不变。
import {
  AssetViewKind,
  type AssetViewSync,
  type BuybackView,
  type ContainerView,
  type ItemInstanceView,
  type PendingClaimView,
  type PendingMark,
  type SettingsView,
  type StackView,
  type WalletView,
} from "../../gen/shj/v1/asset_pb";
import type { ContainerKind } from "../../gen/shj/v1/asset_types_pb";

export interface AssetState {
  readonly containers: ReadonlyMap<string, ContainerView>;
  readonly items: ReadonlyMap<string, ItemInstanceView>;
  readonly stacks: ReadonlyMap<string, StackView>;
  readonly wallets: ReadonlyMap<string, WalletView>;
  /** 服务端给的进行中命令（重连恢复用，FR-NET-002），按 request_id。 */
  readonly pendingMarks: ReadonlyMap<string, PendingMark>;
  readonly buyback: BuybackView | null;
  readonly pendingClaims: PendingClaimView | null;
  readonly settings: SettingsView | null;
  /** 最近一次视图所用的配置哈希；资产命令的 config_hash_seen 取它。 */
  readonly configHash: string;
  /** 已收到过整份快照的视图种类；没收到的种类界面显示加载中，不显示 0。 */
  readonly loaded: ReadonlySet<AssetViewKind>;
}

export const ALL_VIEW_KINDS: readonly AssetViewKind[] = [
  AssetViewKind.CONTAINERS,
  AssetViewKind.WALLETS,
  AssetViewKind.BUYBACK,
  AssetViewKind.PENDING_CLAIMS,
  AssetViewKind.SETTINGS,
  AssetViewKind.PENDING_MARKS,
];

export const EMPTY_ASSETS: AssetState = Object.freeze({
  containers: new Map(),
  items: new Map(),
  stacks: new Map(),
  wallets: new Map(),
  pendingMarks: new Map(),
  buyback: null,
  pendingClaims: null,
  settings: null,
  configHash: "",
  loaded: new Set<AssetViewKind>(),
});

interface Versioned {
  readonly version: bigint;
}

/** 按 ID 覆盖；带版本的对象旧版本不覆盖新版本（乱序到达）。 */
function overlay<T>(base: ReadonlyMap<string, T>, incoming: readonly T[], idOf: (v: T) => string, versionOf?: (v: T) => bigint): Map<string, T> {
  const next = new Map(base);
  for (const v of incoming) {
    const id = idOf(v);
    const cur = next.get(id);
    if (cur !== undefined && versionOf !== undefined && versionOf(v) < versionOf(cur)) continue;
    next.set(id, v);
  }
  return next;
}

const ver = (v: Versioned): bigint => v.version;

function without<T>(base: ReadonlyMap<string, T>, ids: readonly string[]): Map<string, T> {
  const next = new Map(base);
  ids.forEach((id) => next.delete(id));
  return next;
}

function applyFull(state: AssetState, sync: AssetViewSync, kinds: ReadonlySet<AssetViewKind>): AssetState {
  const has = (k: AssetViewKind): boolean => kinds.has(k);
  const fresh = <T>(list: readonly T[], idOf: (v: T) => string): Map<string, T> => overlay(new Map<string, T>(), list, idOf);
  const containers = has(AssetViewKind.CONTAINERS);
  return {
    containers: containers ? fresh(sync.containers, (c) => c.containerId) : state.containers,
    items: containers ? fresh(sync.items, (i) => i.instanceId) : state.items,
    stacks: containers ? fresh(sync.stacks, (s) => s.stackId) : state.stacks,
    wallets: has(AssetViewKind.WALLETS) ? fresh(sync.wallets, (w) => w.currencyId) : state.wallets,
    pendingMarks: has(AssetViewKind.PENDING_MARKS) ? fresh(sync.pending, (m) => m.requestId) : state.pendingMarks,
    buyback: has(AssetViewKind.BUYBACK) ? (sync.buyback ?? null) : state.buyback,
    pendingClaims: has(AssetViewKind.PENDING_CLAIMS) ? (sync.pendingClaims ?? null) : state.pendingClaims,
    settings: has(AssetViewKind.SETTINGS) ? (sync.settings ?? null) : state.settings,
    configHash: sync.configHash === "" ? state.configHash : sync.configHash,
    loaded: new Set([...state.loaded, ...kinds]),
  };
}

function applyDelta(state: AssetState, sync: AssetViewSync): AssetState {
  const removed = sync.removedItemIds;
  return {
    ...state,
    containers: overlay(state.containers, sync.containers, (c) => c.containerId, ver),
    items: without(overlay(state.items, sync.items, (i) => i.instanceId, ver), removed),
    stacks: without(overlay(state.stacks, sync.stacks, (s) => s.stackId, ver), removed),
    wallets: overlay(state.wallets, sync.wallets, (w) => w.currencyId, ver),
    pendingMarks: overlay(state.pendingMarks, sync.pending, (m) => m.requestId),
    buyback: sync.buyback ?? state.buyback,
    pendingClaims: sync.pendingClaims ?? state.pendingClaims,
    settings: sync.settings ?? state.settings,
    configHash: sync.configHash === "" ? state.configHash : sync.configHash,
  };
}

/**
 * 应用一条服务端视图。full = true 时，kinds 是当初请求的种类（空或不给＝全部），这些种类整体替换；
 * full = false 时按 ID 覆盖，removed_item_ids 删除。
 */
export function applyAssetViewSync(state: AssetState, sync: AssetViewSync, kinds: readonly AssetViewKind[] = []): AssetState {
  if (!sync.full) return Object.freeze(applyDelta(state, sync));
  const set = new Set(kinds.length === 0 ? ALL_VIEW_KINDS : kinds);
  return Object.freeze(applyFull(state, sync, set));
}

/** 命令有了最终结果：服务端已清掉它的待处理标记，这里同步去掉同一 request_id 的标记（不改任何数量与位置）。 */
export function clearPendingOf(state: AssetState, requestId: string): AssetState {
  const marked = state.pendingMarks.has(requestId);
  const items = [...state.items.values()].filter((i) => i.pendingRequestId === requestId);
  const stacks = [...state.stacks.values()].filter((s) => s.pendingRequestId === requestId);
  if (!marked && items.length === 0 && stacks.length === 0) return state;
  return Object.freeze({
    ...state,
    pendingMarks: without(state.pendingMarks, [requestId]),
    items: overlay(state.items, items.map((i) => ({ ...i, pendingRequestId: "" })), (i) => i.instanceId),
    stacks: overlay(state.stacks, stacks.map((s) => ({ ...s, pendingRequestId: "" })), (s) => s.stackId),
  });
}

export const isLoaded = (state: AssetState, kind: AssetViewKind): boolean => state.loaded.has(kind);

export function containerOf(state: AssetState, kind: ContainerKind): ContainerView | null {
  for (const c of state.containers.values()) if (c.kind === kind) return c;
  return null;
}

export interface ContainerEntry {
  readonly slot: number;
  readonly itemId: string;
  /** 穿戴位 ID（仅穿戴容器）。 */
  readonly equipSlot: string;
  readonly instance: ItemInstanceView | null;
  readonly stack: StackView | null;
}

/** 一个容器里的物品，按服务端格位排序。 */
export function containerEntries(state: AssetState, kind: ContainerKind): readonly ContainerEntry[] {
  const c = containerOf(state, kind);
  if (c === null) return [];
  return [...c.slots]
    .sort((a, b) => a.slot - b.slot)
    .map((s) => ({ slot: s.slot, itemId: s.itemId, equipSlot: s.equipSlot, instance: state.items.get(s.itemId) ?? null, stack: state.stacks.get(s.itemId) ?? null }));
}

export const walletOf = (state: AssetState, currencyId: string): WalletView | null => state.wallets.get(currencyId) ?? null;

/** 服务端视图里这个对象是否带待处理标记（实例、堆叠的 pending_request_id，或进行中命令的对象）。 */
export function markedPending(state: AssetState, id: string): boolean {
  if ((state.items.get(id)?.pendingRequestId ?? "") !== "") return true;
  if ((state.stacks.get(id)?.pendingRequestId ?? "") !== "") return true;
  for (const m of state.pendingMarks.values()) if (m.targetIds.includes(id)) return true;
  return false;
}
