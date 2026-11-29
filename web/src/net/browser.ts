// 浏览器环境的套接字、时钟与重连策略。状态机本身不依赖这里，测试用 src/net/testing。
import { createNetClient, type NetClient } from "./client";
import type { Clock, ReconnectPolicy, SocketFactory, TimerId } from "./connection";
import policy from "./reconnect-policy.json";
import { createRequestIdGenerator } from "./request-id";

const BPS_SCALE = 10000;

/** 重连节奏。取值与 WORLD-NET-V1 的 net.reconnect_* 一致（P1-D01），抖动按万分比存、这里换成比例。 */
export const RECONNECT_POLICY: ReconnectPolicy = {
  baseDelayMs: policy.baseDelayMs,
  maxDelayMs: policy.maxDelayMs,
  maxAttempts: policy.maxAttempts,
  jitterRatio: policy.jitterBps / BPS_SCALE,
  handshakeTimeoutMs: policy.handshakeTimeoutMs,
};

export const browserClock: Clock = {
  now: () => Date.now(),
  setTimeout: (fn, ms) => window.setTimeout(fn, ms) as TimerId,
  clearTimeout: (id) => window.clearTimeout(id),
};

export const browserSockets: SocketFactory = {
  open(url, handlers) {
    const ws = new WebSocket(url);
    ws.binaryType = "arraybuffer";
    ws.onopen = () => handlers.onOpen();
    ws.onmessage = (e: MessageEvent<unknown>) => {
      if (e.data instanceof ArrayBuffer) handlers.onMessage(new Uint8Array(e.data));
    };
    ws.onclose = () => handlers.onClose();
    return {
      send: (bytes) => ws.send(bytes),
      close: () => {
        ws.onclose = null;
        ws.close();
      },
    };
  },
};

export interface BrowserNetClientOptions {
  readonly url: string;
  readonly clientBuild: string;
  /** 每次连接前取新的一次性票据（选角接口换票；null 表示会话已失效）。 */
  readonly acquireTicket: () => Promise<string | null>;
}

/** 浏览器里的网络客户端：真实套接字与时钟、取自配置的重连节奏。 */
export function createBrowserNetClient(options: BrowserNetClientOptions): NetClient {
  return createNetClient({
    ...options,
    socket: browserSockets,
    clock: browserClock,
    random: Math.random,
    policy: RECONNECT_POLICY,
    requestIds: createRequestIdGenerator(),
  });
}
