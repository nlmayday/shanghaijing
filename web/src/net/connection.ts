// 连接与重连状态机（05_technology/01 §4.1、§7；04_ux/02 §7）。
// 纯逻辑：套接字、时钟、随机源、票据来源都通过接口注入，测试用假服务器与假时钟。
// 心跳间隔、断线判定时长、单帧上限、请求超时只取握手下发值；重连节奏取注入的策略，不写死。
import { create } from "@bufbuild/protobuf";
import { HandshakeRequestSchema, HeartbeatSchema, PayloadClass } from "../gen/shj/v1/common_pb";
import { ErrorCode } from "../gen/shj/v1/errors_pb";
import type { CopyKey } from "../i18n";
import {
  CLIENT_PROTOCOL_VERSION,
  createDecoder,
  encodeEnvelope,
  evaluateHandshake,
  payloadClassOf,
  type ConnectionParams,
  type DecodedFrame,
  type KnownPayload,
} from "./codec";
import { describeError, disconnectAction } from "./errors";
import type { RequestIdGenerator } from "./request-id";

export type TimerId = number & { readonly __timer: unique symbol };

export interface Clock {
  now(): number;
  setTimeout(fn: () => void, ms: number): TimerId;
  clearTimeout(id: TimerId): void;
}

export interface SocketHandlers {
  onOpen(): void;
  onMessage(bytes: Uint8Array): void;
  onClose(): void;
}

export interface SocketHandle {
  send(bytes: Uint8Array): void;
  close(): void;
}

export interface SocketFactory {
  open(url: string, handlers: SocketHandlers): SocketHandle;
}

export interface ReconnectPolicy {
  readonly baseDelayMs: number;
  readonly maxDelayMs: number;
  /** 连续失败超过这个次数进入“已放弃”，等用户操作。 */
  readonly maxAttempts: number;
  /** 0–1：每次间隔在 [间隔×(1−比例), 间隔] 里随机。 */
  readonly jitterRatio: number;
  /** 握手发出后多久没有回应算失败（握手前还没有服务端下发的参数）。 */
  readonly handshakeTimeoutMs: number;
}

export type ConnectionStatus =
  | "idle"
  | "connecting"
  | "handshaking"
  | "online"
  | "reconnecting"
  | "gave-up"
  | "session-lost"
  | "upgrade-required"
  | "closed";

export interface ConnectionState {
  readonly status: ConnectionStatus;
  /** 当前连续失败次数；在线时为 0。 */
  readonly attempt: number;
  /** 最近一次失败的文案键。 */
  readonly copyKey?: CopyKey;
  /** 最近一次失败的服务端错误码。 */
  readonly errorCode?: number;
  /** 重连中：下一次尝试的时间。 */
  readonly nextAttemptAt?: number;
  readonly params?: ConnectionParams;
  readonly connectionId?: string;
  /** 最近一次心跳往返时延（毫秒）；上线前和重连后为空。更新不触发订阅，使用方轮询 getState()。 */
  readonly rttMs?: number;
  /**
   * 重连握手时服务端构建号与本页第一次握手时不同：服务端已重新部署，本页跑的还是旧脚本，应提示刷新
   * （2026-12-15：用户只重连不刷新，修复没生效）。一旦为真就保持到刷新。
   */
  readonly newBuild?: boolean;
}

/** 全部合法迁移边。测试逐条走到。 */
export const TRANSITIONS: readonly (readonly [ConnectionStatus, ConnectionStatus])[] = [
  ["idle", "connecting"],
  ["connecting", "handshaking"],
  ["connecting", "reconnecting"],
  ["connecting", "gave-up"],
  ["connecting", "session-lost"],
  ["handshaking", "online"],
  ["handshaking", "reconnecting"],
  ["handshaking", "gave-up"],
  ["handshaking", "upgrade-required"],
  ["handshaking", "session-lost"],
  ["online", "reconnecting"],
  ["online", "upgrade-required"],
  ["online", "session-lost"],
  ["reconnecting", "connecting"],
  ["gave-up", "connecting"],
  ["session-lost", "connecting"],
  ["closed", "connecting"],
  ["connecting", "closed"],
  ["handshaking", "closed"],
  ["online", "closed"],
  ["reconnecting", "closed"],
  ["gave-up", "closed"],
  ["session-lost", "closed"],
];

const ALLOWED = new Set(TRANSITIONS.map(([a, b]) => `${a}->${b}`));

export function reconnectDelayMs(policy: ReconnectPolicy, attempt: number, random: () => number): number {
  const raw = Math.min(policy.maxDelayMs, policy.baseDelayMs * 2 ** Math.max(0, attempt - 1));
  return Math.round(raw * (1 - policy.jitterRatio) + raw * policy.jitterRatio * random());
}

export interface ConnectionDeps {
  readonly url: string;
  readonly socket: SocketFactory;
  readonly clock: Clock;
  readonly random: () => number;
  readonly policy: ReconnectPolicy;
  readonly requestIds: RequestIdGenerator;
  readonly clientBuild: string;
  /** 每次建立连接前取一张新的一次性票据；null 表示会话已失效，抛错表示暂时取不到。 */
  readonly acquireTicket: () => Promise<string | null>;
}

/**
 * 请求状态：queued 离线排队；inflight 已发出等响应；unknown 超时或断线，结果未知；
 * queried 上层已查询过结果、允许重试（重连后服务端确认从未收到的命令也在此状态）；
 * processed 重连后服务端确认已处理（结果看快照与后续下行，不可重发）；done 已收到响应；none 不跟踪或不认识。
 */
export type RequestStatus = "queued" | "inflight" | "unknown" | "queried" | "processed" | "done" | "none";
export type RequestIssue = "frame-too-large" | "offline";

export interface Connection {
  connect(): void;
  disconnect(): void;
  retry(): void;
  /**
   * 发送一条上行消息，返回请求 ID（不带请求 ID 的移动类返回空串）。按负载分类处理：
   * 移动与连接控制类只在线时发，不排队、不跟踪；技能类带请求 ID 以便对上错误回复，也只在线时发；
   * 其余命令类离线排队，发出后跟踪结果，超时或断线变“未知”，不自动重发。
   * requestId：调用方指定请求 ID（资产命令体里的 request_id 须与信封一致；可重试失败用原 ID 重发）。
   */
  send(payload: KnownPayload, requestId?: string): string;
  requestStatus(id: string): RequestStatus;
  /** 上层查询过未知请求的结果后调用；只有“未知”的请求能标记。 */
  markQueried(id: string): boolean;
  /** 只有已标记查询的请求允许重试；沿用同一请求 ID，服务端按它幂等。 */
  retryUnknown(id: string): boolean;
  getState(): ConnectionState;
  subscribe(listener: (state: ConnectionState) => void): () => void;
  onResponse(listener: (requestId: string, frame: DecodedFrame) => void): () => void;
  onPush(listener: (frame: DecodedFrame) => void): () => void;
  onUnknown(listener: (requestId: string) => void): () => void;
  onRequestError(listener: (requestId: string, error: RequestIssue) => void): () => void;
}

interface Entry {
  readonly payload: KnownPayload;
  state: "queued" | "inflight" | "unknown" | "queried" | "processed";
  timer: TimerId | null;
  /** 最近一次发出时在那条连接上的上行 seq；重连握手时按服务端回的 resume_last_seq 对账后清空。 */
  sentSeq: bigint | null;
}

const COMPLETED_MEMORY = 512;

/** 资产命令的中间响应：受理即回的待处理视图（终态是之后的 AssetCommandResult）。 */
/** 走资产网关、受理即回“处理中”视图的请求：资产命令和拾取（服务端 world/assets.Gate）。 */
const GATED: ReadonlySet<string> = new Set(["assetCommand", "pickupRequest"]);

function isInterim(entry: Entry | undefined, frame: DecodedFrame): entry is Entry {
  return entry !== undefined && GATED.has(entry.payload.case ?? "") && frame.envelope.payload.case === "assetViewSync";
}

function listeners<A extends unknown[]>() {
  const set = new Set<(...args: A) => void>();
  return {
    add(fn: (...args: A) => void): () => void {
      set.add(fn);
      return () => set.delete(fn);
    },
    emit: (...args: A): void => set.forEach((fn) => fn(...args)),
  };
}

const detail = (copyKey?: CopyKey, errorCode?: number) => ({
  ...(copyKey === undefined ? {} : { copyKey }),
  ...(errorCode === undefined ? {} : { errorCode }),
});

type SendResult = "sent" | "too-large" | "no-socket";

export function createConnection(deps: ConnectionDeps): Connection {
  const { clock, policy } = deps;
  let state: ConnectionState = { status: "idle", attempt: 0, newBuild: false };
  /** 本页第一次握手成功时的服务端构建号；空表示还没握手过。 */
  let firstServerBuild = "";
  let newBuild = false;
  let generation = 0;
  let socket: SocketHandle | null = null;
  let seq = 0n;
  let ack = 0n;
  /** 最近一次握手成功的连接 ID；下次握手作为 resume_connection_id（P1-B11）。连不上的中间尝试不改它。 */
  let lastConnectionId = "";
  let timers: TimerId[] = [];
  let watchdog: TimerId | null = null;
  const entries = new Map<string, Entry>();
  const completed: string[] = [];
  const decoder = createDecoder();
  const stateListeners = listeners<[ConnectionState]>();
  const responseListeners = listeners<[string, DecodedFrame]>();
  const pushListeners = listeners<[DecodedFrame]>();
  const unknownListeners = listeners<[string]>();
  const errorListeners = listeners<[string, RequestIssue]>();

  const setState = (next: ConnectionState): void => {
    if (next.status !== state.status && !ALLOWED.has(`${state.status}->${next.status}`)) {
      throw new Error(`illegal connection transition ${state.status} -> ${next.status}`);
    }
    state = { ...next, newBuild };
    stateListeners.emit(state);
  };

  const later = (ms: number, fn: () => void): void => {
    timers = [...timers, clock.setTimeout(fn, ms)];
  };

  const clearTimers = (): void => {
    timers.forEach((id) => clock.clearTimeout(id));
    timers = [];
    if (watchdog !== null) clock.clearTimeout(watchdog);
    watchdog = null;
  };

  const markUnknown = (id: string): void => {
    const entry = entries.get(id);
    if (!entry || entry.state !== "inflight") return;
    if (entry.timer !== null) clock.clearTimeout(entry.timer);
    entry.timer = null;
    entry.state = "unknown";
    unknownListeners.emit(id);
  };

  const teardown = (): void => {
    clearTimers();
    generation += 1;
    socket?.close();
    socket = null;
    // 连接没了：已发出未响应的请求结果未知，重连后不重发。
    for (const id of [...entries.keys()]) markUnknown(id);
  };

  const sendFrame = (payload: KnownPayload, requestId: string, limit: number): SendResult => {
    if (!socket) return "no-socket";
    const encoded = encodeEnvelope({ seq: seq + 1n, ack, requestId, payload }, limit);
    if (!encoded.ok) return "too-large";
    seq += 1n;
    socket.send(encoded.bytes);
    return "sent";
  };

  /** 请求多久没有响应算“未知”：只取握手下发的 request_timeout_ms（DEC-2026-116），不以断线时长兜底。 */
  const requestTimeout = (): number => state.params?.requestTimeoutMs ?? 0;

  const flushPending = (): void => {
    const limit = state.params?.maxFrameBytes ?? 0;
    for (const [id, entry] of entries) {
      if (entry.state !== "queued") continue;
      const result = sendFrame(entry.payload, id, limit);
      if (result === "sent") {
        entry.state = "inflight";
        entry.sentSeq = seq;
        entry.timer = clock.setTimeout(() => markUnknown(id), requestTimeout());
      } else if (result === "too-large") {
        entries.delete(id);
        errorListeners.emit(id, "frame-too-large");
      }
    }
  };

  const fail = (copyKey?: CopyKey, errorCode?: number): void => {
    teardown();
    const attempt = state.attempt + 1;
    const info = detail(copyKey, errorCode);
    if (attempt > policy.maxAttempts) {
      setState({ status: "gave-up", attempt, ...info });
      return;
    }
    const delay = reconnectDelayMs(policy, attempt, deps.random);
    setState({ status: "reconnecting", attempt, nextAttemptAt: clock.now() + delay, ...info });
    later(delay, () => open());
  };

  const stop = (status: "upgrade-required" | "session-lost", copyKey: CopyKey, errorCode?: number): void => {
    teardown();
    setState({ status, attempt: state.attempt, ...detail(copyKey, errorCode) });
  };

  /** 握手错误与断开通知的统一处理：版本不兼容与会话失效停止重连，其余带原因重连。 */
  const handleCode = (code: number): void => {
    const copyKey = describeError(code).copyKey;
    const action = disconnectAction(code);
    if (action === "upgrade") stop("upgrade-required", copyKey, code);
    else if (action === "session-lost") stop("session-lost", copyKey, code);
    else fail(copyKey, code);
  };

  const armWatchdog = (): void => {
    const params = state.params;
    if (!params) return;
    if (watchdog !== null) clock.clearTimeout(watchdog);
    watchdog = clock.setTimeout(() => fail(), params.disconnectTimeoutMs);
  };

  const sendHeartbeat = (): void => {
    const hb = create(HeartbeatSchema, { clientTimeUnixMs: BigInt(clock.now()) });
    sendFrame({ case: "heartbeat", value: hb }, "", state.params?.maxFrameBytes ?? 0);
  };

  const heartbeatLoop = (gen: number, intervalMs: number): void => {
    later(intervalMs, () => {
      if (gen !== generation || state.status !== "online") return;
      sendHeartbeat();
      heartbeatLoop(gen, intervalMs);
    });
  };

  /**
   * 重连握手后按服务端回的 resume 字段对账上一连接上“结果未知”的命令（P1-B11）：
   * 已知时，seq 不大于 resume_last_seq 的已被处理（processed），更大的从未到达（queried，允许原 request_id 重发）；
   * 不知道时全部保持 unknown（DEC-2026-116 不自动重发）。对账一次后清掉旧连接的 seq。
   */
  const reconcileResume = (known: boolean, lastSeq: bigint): void => {
    for (const entry of entries.values()) {
      if (known && entry.state === "unknown" && entry.sentSeq !== null) {
        entry.state = entry.sentSeq <= lastSeq ? "processed" : "queried";
      }
      entry.sentSeq = null;
    }
  };

  const onHandshake = (frame: DecodedFrame): void => {
    const outcome = evaluateHandshake(frame.envelope.payload);
    if (outcome.status === "upgrade-required") return stop("upgrade-required", outcome.copyKey);
    if (outcome.status === "session-lost") return stop("session-lost", outcome.copyKey, outcome.errorCode);
    if (outcome.status === "failed") return fail(outcome.copyKey, outcome.errorCode);
    clearTimers();
    reconcileResume(outcome.resumeSeqKnown, outcome.resumeLastSeq);
    lastConnectionId = outcome.connectionId;
    if (firstServerBuild === "") firstServerBuild = outcome.serverBuild;
    else if (outcome.serverBuild !== "" && outcome.serverBuild !== firstServerBuild) newBuild = true;
    setState({ status: "online", attempt: 0, params: outcome.params, connectionId: outcome.connectionId });
    armWatchdog();
    // 握手后立刻测一次延迟（心跳是控制帧，只计入每秒消息总数），HUD 的“—”不用等满第一个间隔。
    sendHeartbeat();
    heartbeatLoop(generation, outcome.params.heartbeatIntervalMs);
    flushPending();
  };

  const forget = (id: string): void => {
    const at = completed.indexOf(id);
    if (at >= 0) completed.splice(at, 1);
  };

  const remember = (id: string): void => {
    completed.push(id);
    if (completed.length > COMPLETED_MEMORY) completed.shift();
  };

  /** 连接控制类下行在这里消化；返回 true 表示不再交给上层。 */
  const consumeControl = (frame: DecodedFrame): boolean => {
    const { payload, requestId } = frame.envelope;
    switch (payload.case) {
      case "heartbeatAck":
        // 心跳确认原样带回发送时刻：往返时延 = 现在 - 发送时刻。不走 setState，避免每次心跳都通知订阅方。
        state = { ...state, rttMs: Math.max(0, clock.now() - Number(payload.value.clientTimeUnixMs)) };
        return true;
      case "disconnectNotice":
        handleCode(payload.value.code);
        return true;
      case "sessionTakenOver":
        stop("session-lost", describeError(ErrorCode.AUTH_SESSION_REVOKED).copyKey, ErrorCode.AUTH_SESSION_REVOKED);
        return true;
      case "error":
        if (requestId !== "" || disconnectAction(payload.value.code) === "reconnect") return false;
        handleCode(payload.value.code);
        return true;
      default:
        return false;
    }
  };

  const onFrame = (frame: DecodedFrame): void => {
    const { envelope } = frame;
    if (envelope.seq > ack) ack = envelope.seq;
    if (state.status === "handshaking") {
      onHandshake(frame);
      return;
    }
    armWatchdog();
    if (consumeControl(frame)) return;
    const id = envelope.requestId;
    if (id === "") {
      pushListeners.emit(frame);
      return;
    }
    if (completed.includes(id)) return; // 重复响应只处理一次
    const entry = entries.get(id);
    if (entry?.timer) clock.clearTimeout(entry.timer);
    if (isInterim(entry, frame)) {
      // 资产命令受理即回的“处理中”视图（P2-B04）：交给上层，但请求还没完成，终态是后面那条。
      // 从受理起重新计一个请求超时：终态迟迟不到时照样转“未知”去查询，按钮不会一直停在“处理中”。
      entry.timer = clock.setTimeout(() => markUnknown(id), requestTimeout());
      responseListeners.emit(id, frame);
      return;
    }
    entries.delete(id);
    remember(id);
    responseListeners.emit(id, frame);
  };

  const sendHandshake = (gen: number, ticket: string): void => {
    setState({ ...state, status: "handshaking" });
    const hs = create(HandshakeRequestSchema, {
      protocolVersion: CLIENT_PROTOCOL_VERSION,
      clientBuild: deps.clientBuild,
      connectionTicket: ticket,
      resumeConnectionId: lastConnectionId,
    });
    sendFrame({ case: "handshakeRequest", value: hs }, "", Number.MAX_SAFE_INTEGER);
    later(policy.handshakeTimeoutMs, () => {
      if (gen === generation && state.status === "handshaking") fail();
    });
  };

  const openSocket = (gen: number, ticket: string): void => {
    socket = deps.socket.open(deps.url, {
      onOpen: () => {
        if (gen === generation) sendHandshake(gen, ticket);
      },
      onMessage: (bytes) => {
        if (gen !== generation) return;
        const frame = decoder.decode(bytes);
        if (frame) onFrame(frame);
      },
      onClose: () => {
        if (gen === generation) fail();
      },
    });
  };

  function open(): void {
    teardown();
    const gen = generation;
    seq = 0n;
    ack = 0n;
    setState({ status: "connecting", attempt: state.attempt });
    // 一次性票据：每次连接都取新的，旧票据不复用。
    Promise.resolve()
      .then(() => deps.acquireTicket())
      .then(
        (ticket) => {
          if (gen !== generation) return;
          if (ticket === null) stop("session-lost", describeError(ErrorCode.AUTH_SESSION_INVALID).copyKey, ErrorCode.AUTH_SESSION_INVALID);
          else openSocket(gen, ticket);
        },
        () => {
          if (gen === generation) fail(describeError(ErrorCode.UNAVAILABLE).copyKey, ErrorCode.UNAVAILABLE);
        },
      );
  }

  const sendUntracked = (payload: KnownPayload, id: string): string => {
    const result = state.status === "online" ? sendFrame(payload, id, state.params?.maxFrameBytes ?? 0) : "no-socket";
    if (result === "no-socket") errorListeners.emit(id, "offline");
    if (result === "too-large") errorListeners.emit(id, "frame-too-large");
    return id;
  };

  return {
    connect() {
      if (state.status === "idle" || state.status === "closed" || state.status === "session-lost") open();
    },
    retry() {
      if (state.status !== "gave-up") return;
      state = { ...state, attempt: 0 };
      open();
    },
    disconnect() {
      if (state.status === "idle" || state.status === "closed" || state.status === "upgrade-required") return;
      teardown();
      setState({ status: "closed", attempt: 0 });
    },
    send(payload, requestId) {
      const cls = payloadClassOf(payload.case);
      if (cls === PayloadClass.MOVE || cls === PayloadClass.CONTROL) return sendUntracked(payload, "");
      const id = requestId ?? deps.requestIds();
      if (cls === PayloadClass.SKILL) return sendUntracked(payload, id);
      const live = entries.get(id);
      if (live?.state === "queued" || live?.state === "inflight") return id;
      // 用原 ID 重发：上一次的回复已处理过，这次的回复要照常交给上层。
      forget(id);
      entries.set(id, { payload, state: "queued", timer: null, sentSeq: null });
      if (state.status === "online") flushPending();
      return id;
    },
    requestStatus(id) {
      const entry = entries.get(id);
      if (entry) return entry.state;
      return completed.includes(id) ? "done" : "none";
    },
    markQueried(id) {
      const entry = entries.get(id);
      if (entry?.state !== "unknown") return false;
      entry.state = "queried";
      return true;
    },
    retryUnknown(id) {
      const entry = entries.get(id);
      if (entry?.state !== "queried") return false;
      entry.state = "queued";
      if (state.status === "online") flushPending();
      return true;
    },
    getState: () => state,
    subscribe: stateListeners.add,
    onResponse: responseListeners.add,
    onPush: pushListeners.add,
    onUnknown: unknownListeners.add,
    onRequestError: errorListeners.add,
  };
}
