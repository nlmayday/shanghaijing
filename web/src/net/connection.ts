// 连接与重连状态机（05_technology/01 §4.1、§7；04_ux/02 §7）。
// 纯逻辑：套接字、时钟、随机源都通过接口注入，测试用假服务器与假时钟。
// 心跳间隔、断线判定时长、单帧上限只取握手下发值；重连节奏取注入的策略，不写死。
import { create } from "@bufbuild/protobuf";
import { HandshakeRequestSchema, HeartbeatSchema } from "../gen/shj/v1/common_pb";
import type { CopyKey } from "../i18n";
import {
  CLIENT_PROTOCOL_VERSION,
  createDecoder,
  encodeEnvelope,
  evaluateHandshake,
  type ConnectionParams,
  type DecodedFrame,
  type KnownPayload,
} from "./codec";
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
  | "upgrade-required"
  | "closed";

export interface ConnectionState {
  readonly status: ConnectionStatus;
  /** 当前连续失败次数；在线时为 0。 */
  readonly attempt: number;
  /** 最近一次失败的文案键。 */
  readonly copyKey?: CopyKey;
  /** 重连中：下一次尝试的时间。 */
  readonly nextAttemptAt?: number;
  readonly params?: ConnectionParams;
  readonly connectionId?: string;
}

/** 全部合法迁移边。测试逐条走到。 */
export const TRANSITIONS: readonly (readonly [ConnectionStatus, ConnectionStatus])[] = [
  ["idle", "connecting"],
  ["connecting", "handshaking"],
  ["connecting", "reconnecting"],
  ["connecting", "gave-up"],
  ["handshaking", "online"],
  ["handshaking", "reconnecting"],
  ["handshaking", "gave-up"],
  ["handshaking", "upgrade-required"],
  ["online", "reconnecting"],
  ["reconnecting", "connecting"],
  ["gave-up", "connecting"],
  ["closed", "connecting"],
  ["connecting", "closed"],
  ["handshaking", "closed"],
  ["online", "closed"],
  ["reconnecting", "closed"],
  ["gave-up", "closed"],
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
}

export interface Connection {
  connect(): void;
  disconnect(): void;
  retry(): void;
  /** 发起请求：离线时排队；断线未确认的在重连后用同一 ID 重发一次。返回请求 ID。 */
  request(payload: KnownPayload): string;
  getState(): ConnectionState;
  subscribe(listener: (state: ConnectionState) => void): () => void;
  onResponse(listener: (requestId: string, frame: DecodedFrame) => void): () => void;
  onPush(listener: (frame: DecodedFrame) => void): () => void;
  onRequestError(listener: (requestId: string, error: "frame-too-large") => void): () => void;
}

interface Pending {
  readonly payload: KnownPayload;
  /** 已在哪个连接代次上发出过。 */
  sentOn: number;
}

const COMPLETED_MEMORY = 512;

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

export function createConnection(deps: ConnectionDeps): Connection {
  const { clock, policy } = deps;
  let state: ConnectionState = { status: "idle", attempt: 0 };
  let generation = 0;
  let socket: SocketHandle | null = null;
  let seq = 0n;
  let ack = 0n;
  let timers: TimerId[] = [];
  let watchdog: TimerId | null = null;
  const pending = new Map<string, Pending>();
  const completed: string[] = [];
  const decoder = createDecoder();
  const stateListeners = listeners<[ConnectionState]>();
  const responseListeners = listeners<[string, DecodedFrame]>();
  const pushListeners = listeners<[DecodedFrame]>();
  const errorListeners = listeners<[string, "frame-too-large"]>();

  const setState = (next: ConnectionState): void => {
    if (next.status !== state.status && !ALLOWED.has(`${state.status}->${next.status}`)) {
      throw new Error(`illegal connection transition ${state.status} -> ${next.status}`);
    }
    state = next;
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

  const teardown = (): void => {
    clearTimers();
    generation += 1;
    socket?.close();
    socket = null;
  };

  const sendFrame = (payload: KnownPayload, requestId: string, limit: number): boolean => {
    if (!socket) return false;
    const encoded = encodeEnvelope({ seq: seq + 1n, ack, requestId, payload }, limit);
    if (!encoded.ok) return false;
    seq += 1n;
    socket.send(encoded.bytes);
    return true;
  };

  const flushPending = (): void => {
    const limit = state.params?.maxFrameBytes ?? 0;
    for (const [id, p] of pending) {
      if (p.sentOn === generation) continue;
      if (sendFrame(p.payload, id, limit)) p.sentOn = generation;
      else {
        pending.delete(id);
        errorListeners.emit(id, "frame-too-large");
      }
    }
  };

  const fail = (copyKey?: CopyKey): void => {
    teardown();
    const attempt = state.attempt + 1;
    const base = copyKey === undefined ? {} : { copyKey };
    if (attempt > policy.maxAttempts) {
      setState({ status: "gave-up", attempt, ...base });
      return;
    }
    const delay = reconnectDelayMs(policy, attempt, deps.random);
    setState({ status: "reconnecting", attempt, nextAttemptAt: clock.now() + delay, ...base });
    later(delay, () => open());
  };

  const armWatchdog = (): void => {
    const params = state.params;
    if (!params) return;
    if (watchdog !== null) clock.clearTimeout(watchdog);
    watchdog = clock.setTimeout(() => fail(), params.disconnectTimeoutMs);
  };

  const heartbeatLoop = (gen: number, intervalMs: number): void => {
    later(intervalMs, () => {
      if (gen !== generation || state.status !== "online") return;
      const hb = create(HeartbeatSchema, { clientTimeUnixMs: BigInt(clock.now()) });
      sendFrame({ case: "heartbeat", value: hb }, "", state.params?.maxFrameBytes ?? 0);
      heartbeatLoop(gen, intervalMs);
    });
  };

  const onHandshake = (frame: DecodedFrame): void => {
    const outcome = evaluateHandshake(frame.envelope.payload);
    if (outcome.status === "upgrade-required") {
      teardown();
      setState({ status: "upgrade-required", attempt: state.attempt, copyKey: outcome.copyKey });
      return;
    }
    if (outcome.status === "failed") {
      fail(outcome.copyKey);
      return;
    }
    clearTimers();
    setState({ status: "online", attempt: 0, params: outcome.params, connectionId: outcome.connectionId });
    armWatchdog();
    heartbeatLoop(generation, outcome.params.heartbeatIntervalMs);
    flushPending();
  };

  const remember = (id: string): void => {
    completed.push(id);
    if (completed.length > COMPLETED_MEMORY) completed.shift();
  };

  const onFrame = (frame: DecodedFrame): void => {
    const { envelope } = frame;
    if (envelope.seq > ack) ack = envelope.seq;
    if (state.status === "handshaking") {
      onHandshake(frame);
      return;
    }
    armWatchdog();
    const id = envelope.requestId;
    if (id === "") {
      pushListeners.emit(frame);
      return;
    }
    if (completed.includes(id)) return; // 重复响应只处理一次
    pending.delete(id);
    remember(id);
    responseListeners.emit(id, frame);
  };

  const sendHandshake = (gen: number): void => {
    setState({ ...state, status: "handshaking" });
    const hs = create(HandshakeRequestSchema, { protocolVersion: CLIENT_PROTOCOL_VERSION, clientBuild: deps.clientBuild });
    sendFrame({ case: "handshakeRequest", value: hs }, "", Number.MAX_SAFE_INTEGER);
    later(policy.handshakeTimeoutMs, () => {
      if (gen === generation && state.status === "handshaking") fail();
    });
  };

  function open(): void {
    teardown();
    const gen = generation;
    seq = 0n;
    ack = 0n;
    setState({ status: "connecting", attempt: state.attempt });
    socket = deps.socket.open(deps.url, {
      onOpen: () => {
        if (gen === generation) sendHandshake(gen);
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
  }

  return {
    connect() {
      if (state.status === "idle" || state.status === "closed") open();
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
    request(payload) {
      const id = deps.requestIds();
      pending.set(id, { payload, sentOn: -1 });
      if (state.status === "online") flushPending();
      return id;
    },
    getState: () => state,
    subscribe: stateListeners.add,
    onResponse: responseListeners.add,
    onPush: pushListeners.add,
    onRequestError: errorListeners.add,
  };
}
