// 选角“进入”的装配：票据来源、网关地址、浏览器网络客户端，然后走 enterWorld。
// 本模块和它引用的网络层、世界状态层都在世界分包里，点“进入”时才加载。
import { ErrorCode } from "../gen/shj/v1/errors_pb";
import { describeError, type Clock, type NetClient } from "../net";
import { browserClock, createBrowserNetClient, type BrowserNetClientOptions } from "../net/browser";
import type { AccountState, PendingTicket } from "../state/account";
import config from "./enter-config.json";
import { enterWorld, type EnterWorldResult } from "./enter";
import { createNetFeed } from "./feed";

const WS_SCHEME = /^wss?:\/\//iu;
const HTTP_TO_WS: Readonly<Record<string, string>> = { "http:": "ws:", "https:": "wss:" };

/** 网关 WebSocket 地址：网关路径是 ws/wss 地址就原样用，否则接在接口地址（空则页面同源）后面并换成 ws 协议。 */
export function gatewayUrl(base: string, path: string, origin: string): string {
  if (WS_SCHEME.test(path)) return path;
  const url = new URL(path.startsWith("/") ? path : `/${path}`, base === "" ? origin : base);
  url.protocol = HTTP_TO_WS[url.protocol] ?? "wss:";
  return url.toString();
}

export interface TicketStoreLike {
  get(): AccountState;
  selectCharacter(characterId: string): Promise<boolean>;
  takeTicket(): PendingTicket | null;
  noteRequestTimeoutMs?(ms: number): void;
}

/**
 * 网络层每次连接前取一张新票据。选角时已换到的第一张直接用；之后（重连）重新选角换新的。
 * 会话失效返回 null（网络层据此停止重连）；其他失败抛错（按暂时失败退避重连）。
 */
export function createTicketSource(
  store: TicketStoreLike,
  characterId: string,
  now: () => number,
  marginMs: number,
): () => Promise<string | null> {
  return async () => {
    const pending = store.get().pendingTicket;
    if (pending !== null && pending.expiresAtMs - now() > marginMs) return store.takeTicket()?.ticket ?? null;
    if (!(await store.selectCharacter(characterId))) {
      const op = store.get().operation;
      if (op.status === "failed" && op.error.kind === "session-expired") return null;
      throw new Error("connection ticket unavailable");
    }
    const fresh = store.takeTicket();
    if (fresh === null) throw new Error("connection ticket missing");
    return fresh.ticket;
  };
}

export interface EnterFromRosterOptions {
  readonly store: TicketStoreLike;
  readonly characterId: string;
  readonly baseUrl: string;
  readonly origin: string;
  readonly clientBuild: string;
  readonly now: () => number;
  readonly clock?: Clock;
  readonly createNet?: (options: BrowserNetClientOptions) => NetClient;
}

/** 选角接口已经换到票据之后调用：握手 → 进入世界 → 首个快照。成功后世界页从 handoff 取走连接。 */
export function enterFromRoster(options: EnterFromRosterOptions): Promise<EnterWorldResult> {
  const pending = options.store.get().pendingTicket;
  if (pending === null) {
    return Promise.resolve({ ok: false, code: ErrorCode.UNAVAILABLE, copyKey: describeError(ErrorCode.UNAVAILABLE).copyKey });
  }
  const net = (options.createNet ?? createBrowserNetClient)({
    url: gatewayUrl(options.baseUrl, pending.gatewayPath, options.origin),
    clientBuild: options.clientBuild,
    acquireTicket: createTicketSource(options.store, options.characterId, options.now, config.ticketRefreshMarginMs),
  });
  // 每次握手成功（含重连）都把 request_timeout_ms 交给账号层，选角自动重试的总等待上限按它算（DEC-2026-132）。
  const noteTimeout = options.store.noteRequestTimeoutMs;
  if (noteTimeout !== undefined) {
    net.subscribeState((s) => {
      if (s.params) noteTimeout(s.params.requestTimeoutMs);
    });
  }
  return enterWorld({
    net,
    characterId: options.characterId,
    createFeed: createNetFeed,
    clock: options.clock ?? browserClock,
    timeoutMs: config.enterTimeoutMs,
    mapContentHash: "",
  });
}
