// 资产通道的开发探针（P2-B04 联调 e2e 用）：挂到 window.__shjAsset。只在开发与 devhost 构建里由世界页动态导入
// （__SHJ_DEV_PAGES__ 判断，正式构建里连同本文件被摇掉）。读：资产会话的快照摘要、收到的资产下行记录。
// 写（只为联调，界面不会这样用）：发一条整理背包命令、丢弃背包里的一件（P2-C16 把测试号背包清回起点）、用同一个 request_id 原样重发、发结果查询。
import { create } from "@bufbuild/protobuf";
import { AssetQueryStatus, AssetResult, AssetResultQuerySchema, AssetViewKind, type AssetViewSync } from "../gen/shj/v1/asset_pb";
import { ContainerKind, ItemLocation, StackCategory } from "../gen/shj/v1/asset_types_pb";
import { ErrorCode } from "../gen/shj/v1/errors_pb";
import type { DownlinkMessage, KnownPayload, NetClient } from "../net";
import type { AssetSession } from "../state/asset";
import { discardSpec } from "../state/asset/bag-commands";
import { claimSpec, sortSpec } from "../state/asset/inventory-commands";
import type { AssetCommandSpec } from "../state/asset/command";
import { containerOf, type AssetState } from "../state/asset/view";

export interface AssetLogEntry {
  readonly type: "view" | "result" | "query" | "error";
  /** 信封上的请求 ID（推送为空）。 */
  readonly envelopeRequestId: string;
  readonly requestId: string;
  readonly full: boolean;
  readonly kinds: readonly string[];
  readonly containerKinds: readonly string[];
  readonly walletCount: number;
  readonly pending: readonly string[];
  readonly pendingCleared: readonly string[];
  readonly result: string;
  readonly errorCode: string;
  readonly status: string;
}

export interface AssetProbeSnapshot {
  readonly link: string;
  readonly loaded: readonly string[];
  readonly containers: readonly { readonly kind: string; readonly id: string; readonly capacity: number }[];
  readonly wallets: readonly { readonly currencyId: string; readonly balance: string }[];
  readonly commands: readonly { readonly key: string; readonly requestId: string; readonly phase: string; readonly errorCode: string }[];
  readonly pendingMarks: readonly string[];
  /** 持有物（服务端视图里的实例与堆叠），P2-C16 重复点击 e2e 核对用。 */
  readonly holdings: readonly Holding[];
}

export interface Holding {
  readonly id: string;
  readonly templateId: string;
  readonly location: string;
  /** 实例记 1，堆叠记数量。 */
  readonly amount: number;
  /** 能不能走丢弃命令：在普通背包里、不是任务物品、没锁定。 */
  readonly discardable: boolean;
  /** 任务物品：在任务背包里，不占普通背包格（位置同样记 BAG）。 */
  readonly questItem: boolean;
}

export interface AssetProbe {
  snapshot(): AssetProbeSnapshot;
  log(): readonly AssetLogEntry[];
  /** 整理背包（会话提交，走正常的等待模型）；返回 request_id，背包还没视图或被拦时为 null。 */
  sortBag(): string | null;
  /** 领取全部奖励暂存（同上；不依赖容器 ID）。上一条可重试时按原 request_id 重发。 */
  claimAll(): string | null;
  /** 丢弃背包里的一件（装备整件、堆叠整堆，走正式的丢弃命令）；不在背包里或被拦时为 null。 */
  discard(id: string): string | null;
  /** 用同一个 request_id 原样重发探针发过的那条命令体（幂等联调）。 */
  resend(requestId: string): void;
  query(requestId: string): void;
}

declare global {
  interface Window {
    __shjAsset?: AssetProbe;
  }
}

const EMPTY_VIEW = { full: false, kinds: [], containerKinds: [], walletCount: 0, pending: [], pendingCleared: [] } as const;
const NONE = { result: "", errorCode: "", status: "" } as const;

function viewFields(v: AssetViewSync | undefined): Pick<AssetLogEntry, "full" | "kinds" | "containerKinds" | "walletCount" | "pending" | "pendingCleared"> {
  if (v === undefined) return EMPTY_VIEW;
  return {
    full: v.full,
    kinds: v.kindsIncluded.map((k) => AssetViewKind[k] ?? String(k)),
    containerKinds: v.containers.map((c) => ContainerKind[c.kind] ?? String(c.kind)),
    walletCount: v.wallets.length,
    pending: v.pending.map((m) => m.requestId),
    pendingCleared: [...v.pendingCleared],
  };
}

function entryOf(message: DownlinkMessage): AssetLogEntry | null {
  const { payload, requestId } = message.envelope;
  const base = { envelopeRequestId: requestId };
  if (payload.case === "assetViewSync") return { ...base, type: "view", requestId: "", ...viewFields(payload.value), ...NONE };
  if (payload.case === "assetCommandResult") {
    const r = payload.value;
    return { ...base, type: "result", requestId: r.requestId, ...viewFields(r.views), result: AssetResult[r.result] ?? "", errorCode: ErrorCode[r.errorCode] ?? "", status: "" };
  }
  if (payload.case === "assetResultQueryReply") {
    const q = payload.value;
    const r = q.result;
    return { ...base, type: "query", requestId: q.requestId, ...viewFields(r?.views), result: r === undefined ? "" : (AssetResult[r.result] ?? ""), errorCode: r === undefined ? "" : (ErrorCode[r.errorCode] ?? ""), status: AssetQueryStatus[q.status] ?? "" };
  }
  if (payload.case === "error" && requestId !== "") return { ...base, type: "error", requestId: "", ...EMPTY_VIEW, result: "", errorCode: ErrorCode[payload.value.code] ?? "", status: "" };
  return null;
}

/** 背包里一件物品的丢弃命令：装备数量填 0，堆叠整堆；不在背包里（穿戴中、仓库里）或不存在为 null。 */
export function discardSpecFor(assets: AssetState, id: string): AssetCommandSpec | null {
  const item = assets.items.get(id);
  if (item !== undefined) return item.location === ItemLocation.BAG && !item.locked ? discardSpec({ itemId: id, version: item.version }, 0n) : null;
  const stack = assets.stacks.get(id);
  // 任务物品在任务背包里（位置同样记 BAG），按设计丢不掉；锁定的也丢不掉。
  if (stack === undefined || stack.location !== ItemLocation.BAG || stack.category === StackCategory.QUEST_ITEM || stack.locked) return null;
  return discardSpec({ itemId: id, version: stack.version }, stack.amount);
}

export function holdingsOf(assets: AssetState): Holding[] {
  const where = (l: ItemLocation): string => ItemLocation[l] ?? String(l);
  const rows = [
    ...[...assets.items.values()].map((i) => ({ id: i.instanceId, templateId: i.templateId, location: where(i.location), amount: 1, discardable: discardSpecFor(assets, i.instanceId) !== null, questItem: false })),
    ...[...assets.stacks.values()].map((s) => ({ id: s.stackId, templateId: s.templateId, location: where(s.location), amount: Number(s.amount), discardable: discardSpecFor(assets, s.stackId) !== null, questItem: s.category === StackCategory.QUEST_ITEM })),
  ];
  return rows.sort((a, b) => (a.id < b.id ? -1 : a.id > b.id ? 1 : 0));
}

function snapshotOf(session: AssetSession): AssetProbeSnapshot {
  const { assets, commands, link } = session.get();
  return {
    link,
    loaded: [...assets.loaded].map((k) => AssetViewKind[k] ?? String(k)),
    containers: [...assets.containers.values()].map((c) => ({ kind: ContainerKind[c.kind] ?? String(c.kind), id: c.containerId, capacity: c.capacity })),
    wallets: [...assets.wallets.values()].map((w) => ({ currencyId: w.currencyId, balance: w.balance.toString() })),
    commands: [...commands.values()].map((e) => ({ key: e.key, requestId: e.requestId, phase: e.phase, errorCode: ErrorCode[e.errorCode] ?? "" })),
    pendingMarks: [...assets.pendingMarks.keys()],
    holdings: holdingsOf(assets),
  };
}

export function attachAssetProbe(net: NetClient, session: AssetSession, clientBuild: string): () => void {
  const entries: AssetLogEntry[] = [];
  const payloads = new Map<string, KnownPayload>();
  const off = net.subscribeDownlink((m) => {
    const e = entryOf(m);
    if (e !== null) entries.push(e);
  });
  const submit = (spec: AssetCommandSpec): string | null => {
    const outcome = session.submit(spec);
    if (outcome !== "sent" && outcome !== "resent") return null;
    const requestId = session.get().commands.get(spec.key)?.requestId ?? null;
    if (requestId !== null) payloads.set(requestId, spec.build({ requestId, configHash: session.get().assets.configHash, clientBuild }));
    return requestId;
  };
  const probe: AssetProbe = {
    snapshot: () => snapshotOf(session),
    log: () => [...entries],
    sortBag() {
      const bag = containerOf(session.get().assets, ContainerKind.BAG);
      return bag === null ? null : submit(sortSpec(ContainerKind.BAG, bag.containerId, bag.version));
    },
    claimAll: () => submit(claimSpec([])),
    discard(id) {
      const spec = discardSpecFor(session.get().assets, id);
      return spec === null ? null : submit(spec);
    },
    resend(requestId) {
      const payload = payloads.get(requestId);
      if (payload !== undefined) net.sendIntent(payload, requestId);
    },
    query(requestId) {
      net.sendIntent({ case: "assetResultQuery", value: create(AssetResultQuerySchema, { requestId }) });
    },
  };
  window.__shjAsset = probe;
  return () => {
    off();
    if (window.__shjAsset === probe) delete window.__shjAsset;
  };
}
