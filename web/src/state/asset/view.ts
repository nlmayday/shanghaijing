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
  type HotbarView,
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
  /** 本角色的快捷栏布局（P2-B16）。 */
  readonly hotbar: HotbarView | null;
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
  AssetViewKind.HOTBAR,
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
  hotbar: null,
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

/** 容器的键：服务端还没建的容器以空 ID 列出（P2-B04），这时按种类区分，免得几个空 ID 容器互相覆盖。 */
const containerKey = (c: ContainerView): string => (c.containerId === "" ? `kind:${c.kind}` : c.containerId);

function without<T>(base: ReadonlyMap<string, T>, ids: readonly string[]): Map<string, T> {
  const next = new Map(base);
  ids.forEach((id) => next.delete(id));
  return next;
}

/** 服务端已结束的命令：删掉标记，并去掉实例、堆叠上同一 request_id 的待处理标记（只在这里清，不改数量与位置）。 */
function clearPending(state: AssetState, requestIds: readonly string[]): AssetState {
  if (requestIds.length === 0) return state;
  const cleared = new Set(requestIds);
  const items = [...state.items.values()].filter((i) => cleared.has(i.pendingRequestId));
  const stacks = [...state.stacks.values()].filter((s) => cleared.has(s.pendingRequestId));
  if (items.length === 0 && stacks.length === 0 && !requestIds.some((id) => state.pendingMarks.has(id))) return state;
  return {
    ...state,
    pendingMarks: without(state.pendingMarks, requestIds),
    items: overlay(state.items, items.map((i) => ({ ...i, pendingRequestId: "" })), (i) => i.instanceId),
    stacks: overlay(state.stacks, stacks.map((s) => ({ ...s, pendingRequestId: "" })), (s) => s.stackId),
  };
}

function applyFull(state: AssetState, sync: AssetViewSync, kinds: ReadonlySet<AssetViewKind>): AssetState {
  const has = (k: AssetViewKind): boolean => kinds.has(k);
  const fresh = <T>(list: readonly T[], idOf: (v: T) => string): Map<string, T> => overlay(new Map<string, T>(), list, idOf);
  const containers = has(AssetViewKind.CONTAINERS);
  return {
    containers: containers ? fresh(sync.containers, containerKey) : state.containers,
    items: containers ? fresh(sync.items, (i) => i.instanceId) : state.items,
    stacks: containers ? fresh(sync.stacks, (s) => s.stackId) : state.stacks,
    wallets: has(AssetViewKind.WALLETS) ? fresh(sync.wallets, (w) => w.currencyId) : state.wallets,
    pendingMarks: has(AssetViewKind.PENDING_MARKS) ? fresh(sync.pending, (m) => m.requestId) : state.pendingMarks,
    buyback: has(AssetViewKind.BUYBACK) ? (sync.buyback ?? null) : state.buyback,
    pendingClaims: has(AssetViewKind.PENDING_CLAIMS) ? (sync.pendingClaims ?? null) : state.pendingClaims,
    settings: has(AssetViewKind.SETTINGS) ? (sync.settings ?? null) : state.settings,
    hotbar: has(AssetViewKind.HOTBAR) ? (sync.hotbar ?? null) : state.hotbar,
    configHash: sync.configHash === "" ? state.configHash : sync.configHash,
    loaded: new Set([...state.loaded, ...kinds]),
  };
}

/**
 * 增量里整个覆盖的容器：原在格里、新视图里不在、也不在任何容器里的物品已离开（proto AssetViewSync.full 注释，
 * 丢弃、喝掉最后一瓶不另发 removed_item_ids）。本次带了详情的不算（位置由详情说明）；旧版本没生效的容器不算。
 */
function departedIds(state: AssetState, containers: ReadonlyMap<string, ContainerView>, sync: AssetViewSync): string[] {
  const held = new Set([...containers.values()].flatMap((c) => c.slots.map((s) => s.itemId)));
  const detailed = new Set([...sync.items.map((i) => i.instanceId), ...sync.stacks.map((st) => st.stackId)]);
  return sync.containers.flatMap((c) => {
    const key = containerKey(c);
    if (containers.get(key) !== c) return [];
    return (state.containers.get(key)?.slots ?? []).map((s) => s.itemId).filter((id) => !held.has(id) && !detailed.has(id));
  });
}

function applyDelta(state: AssetState, sync: AssetViewSync): AssetState {
  const containers = overlay(state.containers, sync.containers, containerKey, ver);
  const removed = [...sync.removedItemIds, ...departedIds(state, containers, sync)];
  const merged: AssetState = {
    ...state,
    containers,
    items: without(overlay(state.items, sync.items, (i) => i.instanceId, ver), removed),
    stacks: without(overlay(state.stacks, sync.stacks, (s) => s.stackId, ver), removed),
    wallets: overlay(state.wallets, sync.wallets, (w) => w.currencyId, ver),
    pendingMarks: overlay(state.pendingMarks, sync.pending, (m) => m.requestId),
    buyback: sync.buyback ?? state.buyback,
    pendingClaims: sync.pendingClaims ?? state.pendingClaims,
    settings: sync.settings ?? state.settings,
    hotbar: sync.hotbar ?? state.hotbar,
    configHash: sync.configHash === "" ? state.configHash : sync.configHash,
  };
  return clearPending(merged, sync.pendingCleared);
}

const warnEmptyKinds = (detail: string): void => console.warn(`[asset] ${detail}`);
let emptyKindsSink: (detail: string) => void = warnEmptyKinds;

/** 测试用：替换“整份视图没列种类”的告警去处；传 null 恢复默认。 */
export function setEmptyKindsSink(sink: ((detail: string) => void) | null): void {
  emptyKindsSink = sink ?? warnEmptyKinds;
}

/** 整份视图实际替换的种类：只认服务端的 kinds_included（proto 注释：full = true 时服务端保证非空）。 */
export function replacedKinds(sync: AssetViewSync): readonly AssetViewKind[] {
  return sync.full ? sync.kindsIncluded : [];
}

/**
 * 应用一条服务端视图。full = true 时只替换 sync.kinds_included 列出的种类（没列出的保持原样）；
 * 列表为空属服务端违约：什么都不动并告警，不退回“全部种类”（后端 a13d4401 写进 proto 注释的语义）。
 * full = false 时按 ID 覆盖，没带的字段不变，removed_item_ids 删除。两种都按 pending_cleared 清待处理标记。
 */
export function applyAssetViewSync(state: AssetState, sync: AssetViewSync): AssetState {
  if (!sync.full) return Object.freeze(applyDelta(state, sync));
  if (sync.kindsIncluded.length === 0) {
    emptyKindsSink("full asset view without kinds_included ignored");
    return state;
  }
  const full = applyFull(state, sync, new Set(sync.kindsIncluded));
  return Object.freeze(clearPending(full, sync.pendingCleared));
}

/**
 * 兜底：命令有了最终结果但服务端回复没带 views（没有 pending_cleared 可依）时，按 request_id 清待处理标记。
 * 回复带 views 时不用它，清除以服务端的 pending_cleared 为准。
 */
export function clearPendingOf(state: AssetState, requestId: string): AssetState {
  const next = clearPending(state, [requestId]);
  return next === state ? state : Object.freeze(next);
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
