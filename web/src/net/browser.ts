// 浏览器环境的套接字、时钟与重连策略。状态机本身不依赖这里，测试用 src/net/testing。
import type { Clock, ReconnectPolicy, SocketFactory, TimerId } from "./connection";
import policy from "./reconnect-policy.json";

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
