// 资产会话（P2-C01）：把资产视图与命令表接到网络层，资产命令与世界走同一条连接（common.proto 1000–1002、1100–1102）。
// 规则（05_technology/02 §1.1、§2；DEC-2026-116；FR-NET-002）：
// - 只按服务端消息改视图；提交后等结果，不先在本地显示成功；
// - 请求超时或断线先查询（AssetResultQuery），绝不自动重发；只有 FAILED_RETRYABLE 与查询 NOT_FOUND 允许原 request_id 重发；
// - 重连后取整份视图，旧视图保留到新视图到达（不出现资产为 0 的瞬间），按服务端的待处理标记恢复等待状态。
import { create } from "@bufbuild/protobuf";
import {
  AssetQueryStatus,
  AssetResultQuerySchema,
  AssetViewKind,
  AssetViewRequestSchema,
  type AssetCommandResult,
  type AssetResultQueryReply,
  type AssetViewSync,
} from "../../gen/shj/v1/asset_pb";
import { ErrorCode } from "../../gen/shj/v1/errors_pb";
import type { Clock, ConnectionState, DownlinkMessage, IntentIssue, KnownPayload, NetClient, RequestIdGenerator } from "../../net";
import type { TimerId } from "../../net/connection";
import type { AssetCommandSpec } from "./command";
import { entryByRequestId, isActive, operationQuerying, phaseOfResult, targetBusy, type AssetSnapshot, type CommandEntry, type AssetLink, type SubmitOutcome } from "./table";
import { applyAssetViewSync, clearPendingOf, EMPTY_ASSETS, replacedKinds, type AssetState } from "./view";

export type AssetNet = Pick<NetClient, "subscribeDownlink" | "subscribeIssues" | "subscribeState" | "getState"> & {
  sendIntent(payload: KnownPayload, requestId?: string): string;
};

export interface AssetSessionDeps {
  readonly net: AssetNet;
  readonly clock: Clock;
  readonly requestIds: RequestIdGenerator;
  readonly clientBuild: string;
}

export interface AssetSession {
  get(): AssetSnapshot;
  subscribe(listener: () => void): () => void;
  /** 开始：订阅下行并取整份视图；之后每次重新上线都再取一次。 */
  start(): void;
  /** 提交一条资产命令。同一按钮键进行中时不再发；可重试失败时沿用原 request_id 重发。 */
  submit(spec: AssetCommandSpec): SubmitOutcome;
  /** 结果未知的命令手动再查一次（不重发命令）。 */
  query(key: string): void;
  /** 收起已有结果的命令（按钮回到可执行）；进行中的不能收起。 */
  dismiss(key: string): void;
  requestView(kinds?: readonly AssetViewKind[]): void;
  isTargetBusy(id: string): boolean;
  dispose(): void;
}

interface Internals {
  snapshot: AssetSnapshot;
  online: boolean;
  /** 掉线后重新上线、还没收到进图快照：进图前角色不在任何地图循环里，服务端对资产请求只回 WORLD_NOT_IN_MAP。 */
  awaitingMap: boolean;
  /** 重连（或首次进入）后还没回来的整份视图请求。 */
  viewAwaited: boolean;
  /** 重连后发出、还没回复的未决命令查询（request_id）。 */
  readonly resync: Set<string>;
  started: boolean;
  /** 命令的上行负载，按 request_id（可重试时原样重发）。 */
  readonly payloads: Map<string, KnownPayload>;
  /** 查询帧的信封请求 ID → 被查询命令的 request_id。 */
  readonly queries: Map<string, string>;
  /** 视图请求的信封请求 ID → 请求的种类。 */
  readonly views: Map<string, readonly AssetViewKind[]>;
  readonly requery: Map<string, TimerId>;
  /** 收到 ErrorReply 后延迟重发的视图请求与查询。 */
  readonly retries: Set<TimerId>;
  readonly listeners: Set<() => void>;
  readonly offs: (() => void)[];
}

export function createAssetSession(deps: AssetSessionDeps): AssetSession {
  const { net, clock } = deps;
  const s: Internals = {
    snapshot: Object.freeze({ assets: EMPTY_ASSETS, commands: new Map(), link: "offline" as const }),
    online: false,
    awaitingMap: false,
    viewAwaited: false,
    resync: new Set(),
    started: false,
    payloads: new Map(),
    queries: new Map(),
    views: new Map(),
    requery: new Map(),
    retries: new Set(),
    listeners: new Set(),
    offs: [],
  };

  const commit = (assets: AssetState, commands: ReadonlyMap<string, CommandEntry>, link: AssetLink = s.snapshot.link): void => {
    if (assets === s.snapshot.assets && commands === s.snapshot.commands && link === s.snapshot.link) return;
    s.snapshot = Object.freeze({ assets, commands, link });
    s.listeners.forEach((fn) => fn());
  };
  const setLink = (link: AssetLink): void => commit(s.snapshot.assets, s.snapshot.commands, link);
  /** 视图回来、重连时发出的查询都有回复后才放开（DEC-2026-162）。 */
  const finishResync = (): void => {
    if (s.snapshot.link === "resyncing" && !s.viewAwaited && s.resync.size === 0) setLink("online");
  };
  const withEntry = (entry: CommandEntry): ReadonlyMap<string, CommandEntry> => new Map(s.snapshot.commands).set(entry.key, entry);

  const sendQuery = (requestId: string): void => {
    const id = net.sendIntent({ case: "assetResultQuery", value: create(AssetResultQuerySchema, { requestId }) });
    s.queries.set(id, requestId);
  };

  const requestView = (kinds: readonly AssetViewKind[] = []): void => {
    const id = net.sendIntent({ case: "assetViewRequest", value: create(AssetViewRequestSchema, { kinds: [...kinds] }) });
    s.views.set(id, kinds);
  };

  const cancelRequery = (requestId: string): void => {
    const timer = s.requery.get(requestId);
    if (timer !== undefined) clock.clearTimeout(timer);
    s.requery.delete(requestId);
  };

  const toQuerying = (entry: CommandEntry, assets: AssetState = s.snapshot.assets): void => {
    commit(assets, withEntry({ ...entry, phase: "querying" }));
    sendQuery(entry.requestId);
  };

  /** 一条结果（命令回复或查询到的原结果）：先应用服务端给的视图，再按五种结果之一推进命令。 */
  const onResult = (r: AssetCommandResult): void => {
    const viewed = r.views === undefined ? s.snapshot.assets : applyAssetViewSync(s.snapshot.assets, r.views);
    const entry = entryByRequestId(s.snapshot, r.requestId);
    const phase = phaseOfResult(r.result);
    if (phase === "querying") {
      if (entry !== null && isActive(entry)) toQuerying(entry, viewed);
      else commit(viewed, s.snapshot.commands);
      return;
    }
    // 带 views 的结果由服务端的 pending_cleared 清标记；没带 views 时才兜底按 request_id 清。
    const assets = r.views === undefined ? clearPendingOf(viewed, r.requestId) : viewed;
    if (entry === null || !isActive(entry)) return commit(assets, s.snapshot.commands);
    cancelRequery(r.requestId);
    if (phase !== "retryable") s.payloads.delete(r.requestId);
    const slotFull = r.questSlotFull === undefined ? {} : { slotFull: { kind: r.questSlotFull.kind, cap: r.questSlotFull.cap } };
    const lr = r.loadoutRejected;
    const loadout = lr === undefined ? {} : { loadoutRejected: { violation: lr.violation, skillId: lr.skillId, node: lr.node } };
    commit(assets, withEntry({ ...entry, phase, errorCode: r.errorCode, ...slotFull, ...loadout }));
  };

  const onQueryReply = (reply: AssetResultQueryReply): void => {
    handleQueryReply(reply);
    if (s.resync.delete(reply.requestId)) finishResync();
  };

  const handleQueryReply = (reply: AssetResultQueryReply): void => {
    const entry = entryByRequestId(s.snapshot, reply.requestId);
    if (entry === null || entry.phase !== "querying") return;
    if (reply.status === AssetQueryStatus.FOUND && reply.result !== undefined) return onResult(reply.result);
    if (reply.status === AssetQueryStatus.NOT_FOUND && s.payloads.has(entry.requestId)) {
      // 服务端从未受理：可以原 request_id 重发，由玩家再点一次触发（不自动重发）。
      commit(s.snapshot.assets, withEntry({ ...entry, phase: "retryable", errorCode: ErrorCode.UNAVAILABLE }));
      return;
    }
    scheduleRequery(entry.requestId);
  };

  /** 仍在处理（或不知道命令体的恢复命令查无结果）：过一个请求超时再查。没有握手参数（离线）时等重连后的视图。 */
  const scheduleRequery = (requestId: string): void => {
    const ms = net.getState().params?.requestTimeoutMs ?? 0;
    if (ms <= 0 || s.requery.has(requestId)) return;
    s.requery.set(
      requestId,
      clock.setTimeout(() => {
        s.requery.delete(requestId);
        if (entryByRequestId(s.snapshot, requestId)?.phase === "querying") sendQuery(requestId);
      }, ms),
    );
  };

  /** 整份视图里有本客户端不知道的进行中命令：恢复成“查询中”，并查它的结果。 */
  const restoreMarks = (assets: AssetState): void => {
    let commands = s.snapshot.commands;
    const restored: string[] = [];
    for (const m of assets.pendingMarks.values()) {
      if (entryByRequestId({ assets, commands, link: s.snapshot.link }, m.requestId) !== null) continue;
      const entry: CommandEntry = { key: `restored:${m.requestId}`, requestId: m.requestId, operation: m.operation, targetIds: [...m.targetIds], phase: "querying", errorCode: ErrorCode.UNSPECIFIED, restored: true };
      commands = new Map(commands).set(entry.key, entry);
      restored.push(m.requestId);
    }
    commit(assets, commands);
    if (s.snapshot.link === "resyncing") restored.forEach((id) => s.resync.add(id));
    restored.forEach(sendQuery);
  };

  const onView = (sync: AssetViewSync, envelopeId: string): void => {
    const kinds = s.views.get(envelopeId) ?? [];
    s.views.delete(envelopeId);
    const assets = applyAssetViewSync(s.snapshot.assets, sync, kinds);
    const marksReplaced = sync.full && replacedKinds(sync, kinds).includes(AssetViewKind.PENDING_MARKS);
    if (marksReplaced || sync.pending.length > 0) restoreMarks(assets);
    else commit(assets, s.snapshot.commands);
    if (sync.full) {
      s.viewAwaited = false;
      finishResync();
    }
  };

  /** 过一个请求超时再做（没有握手参数时不排，等重连后的整份视图）。 */
  const later = (fn: () => void): void => {
    const ms = net.getState().params?.requestTimeoutMs ?? 0;
    if (ms <= 0) return;
    const timer = clock.setTimeout(() => {
      s.retries.delete(timer);
      fn();
    }, ms);
    s.retries.add(timer);
  };

  /**
   * 服务端用 ErrorReply 回了资产请求（例如重连后世界还没重新进入时回 WORLD_NOT_IN_MAP）：视图请求与查询是只读的，
   * 过一个请求超时再发；命令是没被受理，按可重试处理（原 request_id 由玩家再点一次重发），不停在“处理中”。
   */
  const onErrorReply = (envelopeId: string, code: ErrorCode): void => {
    const kinds = s.views.get(envelopeId);
    if (kinds !== undefined) {
      s.views.delete(envelopeId);
      return later(() => requestView(kinds));
    }
    const queried = s.queries.get(envelopeId);
    if (queried !== undefined) {
      s.queries.delete(envelopeId);
      return later(() => {
        if (entryByRequestId(s.snapshot, queried)?.phase === "querying") sendQuery(queried);
      });
    }
    const entry = entryByRequestId(s.snapshot, envelopeId);
    if (entry === null || entry.phase !== "pending" || !s.payloads.has(entry.requestId)) return;
    commit(s.snapshot.assets, withEntry({ ...entry, phase: "retryable", errorCode: code }));
  };

  const onDownlink = (message: DownlinkMessage): void => {
    const { payload, requestId } = message.envelope;
    if (payload.case === "error") {
      if (requestId !== "") onErrorReply(requestId, payload.value.code);
    } else if (payload.case === "assetCommandResult") onResult(payload.value);
    else if (payload.case === "assetResultQueryReply") {
      s.queries.delete(requestId);
      onQueryReply(payload.value);
    } else if (payload.case === "assetViewSync") onView(payload.value, requestId);
    else if (payload.case === "worldSnapshot" && s.awaitingMap) {
      s.awaitingMap = false;
      beginResync();
    }
  };

  const onIssue = (issue: IntentIssue): void => {
    const id = issue.requestId;
    const queried = s.queries.get(id);
    if (queried !== undefined) {
      s.queries.delete(id);
      if (issue.kind === "unknown") sendQuery(queried); // 查询是只读的，可以再发
      return;
    }
    const kinds = s.views.get(id);
    if (kinds !== undefined) {
      s.views.delete(id);
      if (issue.kind === "unknown") requestView(kinds);
      return;
    }
    const entry = entryByRequestId(s.snapshot, id);
    if (entry === null || entry.phase !== "pending") return;
    if (issue.kind === "unknown") toQuerying(entry);
    else commit(s.snapshot.assets, withEntry({ ...entry, phase: "failed", errorCode: ErrorCode.UNSPECIFIED }));
  };

  /** 连上（首次或重连）：取整份视图，把本客户端进行中的命令都查一遍；都回来之前保持 resyncing。 */
  const beginResync = (): void => {
    s.viewAwaited = true;
    setLink("resyncing");
    requestView();
    for (const entry of s.snapshot.commands.values()) {
      if (!isActive(entry)) continue;
      s.resync.add(entry.requestId);
      toQuerying(entry);
    }
  };

  const onState = (state: ConnectionState): void => {
    const online = state.status === "online";
    if (!online) {
      s.resync.clear();
      s.awaitingMap = false;
      setLink("offline");
    } else if (!s.online && s.started) {
      // 重连：等重新进图的快照（world/reenter.ts 发进入请求）再取视图、查未决命令。
      s.awaitingMap = true;
      setLink("resyncing");
    }
    s.online = online;
  };

  const resend = (entry: CommandEntry): SubmitOutcome | null => {
    const payload = s.payloads.get(entry.requestId);
    if (entry.phase !== "retryable" || payload === undefined) return null;
    commit(s.snapshot.assets, withEntry({ ...entry, phase: "pending", errorCode: ErrorCode.UNSPECIFIED }));
    net.sendIntent(payload, entry.requestId);
    return "resent";
  };

  const sendNew = (spec: AssetCommandSpec): SubmitOutcome => {
    const requestId = deps.requestIds();
    const payload = spec.build({ requestId, configHash: s.snapshot.assets.configHash, clientBuild: deps.clientBuild });
    s.payloads.set(requestId, payload);
    const entry: CommandEntry = { key: spec.key, requestId, operation: spec.operation, targetIds: [...spec.targetIds], phase: "pending", errorCode: ErrorCode.UNSPECIFIED, restored: false };
    commit(s.snapshot.assets, withEntry(entry));
    net.sendIntent(payload, requestId);
    return "sent";
  };

  return {
    get: () => s.snapshot,
    subscribe(listener) {
      s.listeners.add(listener);
      return () => s.listeners.delete(listener);
    },
    start() {
      if (s.started) return;
      s.started = true;
      s.offs.push(net.subscribeDownlink(onDownlink), net.subscribeIssues(onIssue), net.subscribeState(onState));
      s.online = net.getState().status === "online";
      if (s.online) beginResync();
    },
    submit(spec) {
      if (s.snapshot.link !== "online") return "blocked-offline";
      const existing = s.snapshot.commands.get(spec.key);
      if (existing !== undefined && isActive(existing)) return "busy";
      if (operationQuerying(s.snapshot, spec.operation)) return "blocked-querying";
      if (spec.targetIds.some((id) => targetBusy(s.snapshot, id))) return "blocked-target";
      return (existing === undefined ? null : resend(existing)) ?? sendNew(spec);
    },
    query(key) {
      const entry = s.snapshot.commands.get(key);
      if (entry?.phase === "querying") sendQuery(entry.requestId);
    },
    dismiss(key) {
      const entry = s.snapshot.commands.get(key);
      if (entry === undefined || isActive(entry)) return;
      s.payloads.delete(entry.requestId);
      const next = new Map(s.snapshot.commands);
      next.delete(key);
      commit(s.snapshot.assets, next);
    },
    requestView,
    isTargetBusy: (id) => targetBusy(s.snapshot, id),
    dispose() {
      s.offs.splice(0).forEach((off) => off());
      s.requery.forEach((timer) => clock.clearTimeout(timer));
      s.requery.clear();
      s.retries.forEach((timer) => clock.clearTimeout(timer));
      s.retries.clear();
      s.listeners.clear();
    },
  };
}
