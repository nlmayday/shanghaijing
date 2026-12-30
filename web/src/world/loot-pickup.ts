// 拾取意图与结果（P2-C13）：单取、全取都是一条 PickupRequest（108），一个 request_id 带一组掉落（ISS-216）；
// 结果是一条 AssetCommandResult（operation = PICKUP），逐件在 pickups。能否拾取、距离、归属都由服务端判定。
// 提示只对“被别人先拾取”（LOOT_ALREADY_PICKED）与能说明的失败（保护中、背包满）；自然到期不提示（ISS-217）。
// 背包等资产视图随结果的 views 由资产会话更新，这里不管。
import { create } from "@bufbuild/protobuf";
import type { LootDrop, LootNotice, PickResult } from "../app/panels/loot/loot-model";
import { noticeOf } from "../app/panels/loot/loot-model";
import { AssetQueryStatus, AssetResult, AssetResultQuerySchema, type AssetCommandResult, type AssetResultQueryReply } from "../gen/shj/v1/asset_pb";
import { AssetOperation } from "../gen/shj/v1/asset_types_pb";
import { ErrorCode } from "../gen/shj/v1/errors_pb";
import { PickupRequestSchema } from "../gen/shj/v1/world_loot_pb";
import type { DownlinkMessage, IntentIssue } from "../net";
import type { KnownPayload } from "../net/codec";
import { addGains, visibleGains, type Gain, type GainToast } from "../app/panels/hud/pickup-toasts";

export interface LootPickupDeps {
  readonly send: (payload: KnownPayload, requestId?: string) => string;
  readonly subscribeDownlink: (listener: (message: DownlinkMessage) => void) => () => void;
  /** 发送问题（断线时在途请求结果不明、离线没发出去）；给了就按 request_id 查询拾取结果（ISS-409/410）。 */
  readonly subscribeIssues?: (listener: (issue: IntentIssue) => void) => () => void;
  /** 当前地面掉落（取名称用；结果回来时掉落可能已经移除，所以发出时记下名称）。 */
  readonly drops: () => readonly LootDrop[];
  readonly now: () => number;
  /** 拾取结果提示的显示时长（毫秒）。 */
  readonly noticeMs: number;
  /** 成功拾取提示（总指挥 2026-12-14）：显示时长与最多行数，表现参数。 */
  readonly toast: { readonly ms: number; readonly max: number };
  readonly onChange: () => void;
  /** 一条拾取有了结果：ok 为逐件全部成功；错误应答或有任何一件被拒为 false（自动拾取据此退避）。 */
  readonly onSettled?: (requestId: string, ok: boolean) => void;
  /**
   * 两人同时点同一件时，后到的一方被告知“对方的拾取还在处理”（ASSET_PENDING，可重试），不知道结果。
   * 配了就用新的 request_id 静默重试这几件，直到拿到确定结果（真的捡到或“已被拾取”）；间隔从 ms 起逐次翻倍、
   * 不超过 maxMs，最多 attempts 次，到上限仍在处理才提示（总指挥 2026-12-31）。
   */
  readonly pendingRetry?: { readonly ms: number; readonly maxMs: number; readonly attempts: number; readonly schedule: (fn: () => void, ms: number) => void };
}

export interface LootPickup {
  /** 发一条拾取：已在途的条目去掉，全部在途时不发（返回 null）。requestId 来自拾取列表按钮的请求锁；返回实际的 request_id。 */
  pick(dropIds: readonly string[], requestId?: string): string | null;
  pending(): ReadonlySet<string>;
  notices(): readonly LootNotice[];
  /** 此刻还在显示的成功拾取提示（技能栏上方）。 */
  gains(): readonly GainToast[];
  dispose(): void;
}

/** 逐件结果码 → 拾取列表的结果；不提示的返回 null。 */
function pickResultOf(result: AssetResult, code: ErrorCode, exhausted: boolean): PickResult | null {
  if (result === AssetResult.SUCCESS) return "ok";
  switch (code) {
    case ErrorCode.LOOT_ALREADY_PICKED:
      return "taken";
    case ErrorCode.LOOT_PROTECTED:
      return "protected";
    case ErrorCode.BAG_FULL:
      return "bag_full";
    case ErrorCode.ASSET_PENDING:
    case ErrorCode.ASSET_REQUEST_UNKNOWN:
      // 重试期间不提示；重试到上限仍在处理才提示（总指挥 2026-12-31）。没处理的件（查询合并结果里的
      // ASSET_REQUEST_UNKNOWN，ISS-409/410）同样静默重试。
      return exhausted ? "pending" : null;
    default:
      return null;
  }
}

interface Sent {
  readonly dropIds: readonly string[];
  readonly names: ReadonlyMap<string, string>;
  /** 发出时的掉落（名称、品质、数量），成功后进拾取提示。 */
  readonly drops: ReadonlyMap<string, Gain>;
  /** ASSET_PENDING 后第几次重试（首发为 0）。 */
  readonly attempt: number;
}

const RETRY_CODES: ReadonlySet<ErrorCode> = new Set([ErrorCode.ASSET_PENDING, ErrorCode.ASSET_REQUEST_UNKNOWN]);

interface TimedNotice {
  readonly notice: LootNotice;
  readonly untilMs: number;
}

export function createLootPickup(deps: LootPickupDeps): LootPickup {
  const inFlight = new Map<string, Sent>();
  let pendingIds: ReadonlySet<string> = new Set();
  /** 等着重发的条目（仍算在途，按钮保持等待）。 */
  let waiting: ReadonlySet<string> = new Set();
  let timed: readonly TimedNotice[] = [];
  let toasts: readonly GainToast[] = [];

  const refreshPending = (): void => {
    pendingIds = new Set([...[...inFlight.values()].flatMap((s) => s.dropIds), ...waiting]);
  };

  /** 还能重试几次；没配重试时为 -1（ASSET_PENDING 不提示也不重发）。 */
  const retriesLeft = (sent: Sent): number => {
    const cfg = deps.pendingRetry;
    return cfg === undefined ? -1 : Math.max(0, cfg.attempts - sent.attempt);
  };

  const settle = (requestId: string, r: AssetCommandResult | null): void => {
    const sent = inFlight.get(requestId);
    if (sent === undefined) return;
    inFlight.delete(requestId);
    refreshPending();
    const untilMs = deps.now() + deps.noticeMs;
    const fresh = (r?.pickups ?? []).flatMap((p) => {
      const name = sent.names.get(p.dropId);
      const res = pickResultOf(p.result, p.errorCode, retriesLeft(sent) === 0);
      if (name === undefined || res === null) return [];
      const notice = noticeOf({ dropId: p.dropId, name } as LootDrop, res);
      return notice === null ? [] : [{ notice, untilMs }];
    });
    timed = [...timed.filter((t) => !fresh.some((f) => f.notice.dropId === t.notice.dropId)), ...fresh];
    const won = (r?.pickups ?? []).flatMap((p) => (p.result === AssetResult.SUCCESS ? [sent.drops.get(p.dropId)].filter((g): g is Gain => g !== undefined) : []));
    if (won.length > 0) toasts = addGains(toasts, won, deps.now(), deps.toast.ms, deps.toast.max);
    scheduleRetry(sent, r);
    const ok = r !== null && r.pickups.length > 0 && r.pickups.every((p) => p.result === AssetResult.SUCCESS);
    deps.onSettled?.(requestId, ok);
    deps.onChange();
  };

  const send = (ids: readonly string[], base: Pick<Sent, "names" | "drops">, attempt: number, requestId?: string): string => {
    const id = deps.send({ case: "pickupRequest", value: create(PickupRequestSchema, { dropIds: [...ids] }) }, requestId);
    inFlight.set(id, { dropIds: ids, names: base.names, drops: base.drops, attempt });
    refreshPending();
    return id;
  };

  function scheduleRetry(sent: Sent, r: AssetCommandResult | null): void {
    const cfg = deps.pendingRetry;
    if (cfg === undefined || retriesLeft(sent) === 0 || r === null) return;
    const ids = r.pickups.filter((p) => p.result === AssetResult.FAILED_RETRYABLE && RETRY_CODES.has(p.errorCode)).map((p) => p.dropId);
    if (ids.length === 0) return;
    waiting = new Set([...waiting, ...ids]);
    refreshPending();
    cfg.schedule(() => {
      waiting = new Set([...waiting].filter((id) => !ids.includes(id)));
      send(ids, sent, sent.attempt + 1);
      deps.onChange();
    }, Math.min(cfg.ms * 2 ** sent.attempt, cfg.maxMs));
  }

  const query = (requestId: string): void => {
    deps.send({ case: "assetResultQuery", value: create(AssetResultQuerySchema, { requestId }) });
  };

  /** 查询回复：查到原结果照常结算；没受理过用同一 request_id 重发；处理中稍后再查。 */
  const onQueryReply = (q: AssetResultQueryReply): void => {
    const sent = inFlight.get(q.requestId);
    if (sent === undefined) return;
    if (q.status === AssetQueryStatus.FOUND) settle(q.requestId, q.result ?? null);
    else if (q.status === AssetQueryStatus.NOT_FOUND) deps.send({ case: "pickupRequest", value: create(PickupRequestSchema, { dropIds: [...sent.dropIds] }) }, q.requestId);
    else if (q.status === AssetQueryStatus.IN_PROGRESS && deps.pendingRetry) deps.pendingRetry.schedule(() => query(q.requestId), deps.pendingRetry.ms);
    else settle(q.requestId, null);
  };

  const unsubscribeIssues = deps.subscribeIssues?.((issue) => {
    if (!inFlight.has(issue.requestId)) return;
    if (issue.kind === "unknown") query(issue.requestId);
    else settle(issue.requestId, null);
  });

  const unsubscribe = deps.subscribeDownlink((m) => {
    if (m.kind !== "response") return;
    const { payload } = m.envelope;
    if (payload.case === "assetResultQueryReply") return onQueryReply(payload.value);
    if (!inFlight.has(m.requestId)) return;
    if (payload.case === "error") settle(m.requestId, null);
    else if (payload.case === "assetCommandResult" && payload.value.operation === AssetOperation.PICKUP) settle(m.requestId, payload.value);
  });

  return {
    pick(dropIds, requestId) {
      const ids = [...new Set(dropIds)].filter((id) => !pendingIds.has(id));
      if (ids.length === 0) return null;
      const byId = new Map(deps.drops().map((d) => [d.dropId, d]));
      const known = ids.flatMap((id) => {
        const d = byId.get(id);
        return d === undefined ? [] : [d];
      });
      const names = new Map(known.map((d) => [d.dropId, d.name] as const));
      const drops = new Map(known.map((d) => [d.dropId, { name: d.name, quality: d.quality, count: d.count }] as const));
      const id = send(ids, { names, drops }, 0, requestId);
      deps.onChange();
      return id;
    },
    pending: () => pendingIds,
    notices() {
      const now = deps.now();
      if (timed.some((t) => t.untilMs <= now)) timed = timed.filter((t) => t.untilMs > now);
      return timed.map((t) => t.notice);
    },
    gains: () => visibleGains(toasts, deps.now()),
    dispose() {
      unsubscribe();
      unsubscribeIssues?.();
    },
  };
}
