// 世界数据源：状态层 + 意图出口。真实源接网络层下行；模拟源（mock-feed.ts）只在没有服务端时给页面自查用。
import type { KnownPayload } from "../net/codec";
import type { DownlinkMessage, NetClient } from "../net";
import { bindWorldStore, createDefaultWorldStore, type WorldStore } from "../state/world";

export interface WorldFeed {
  readonly store: WorldStore;
  /** 是否为本地模拟（调试面板据此标注）。 */
  readonly simulated: boolean;
  /** 发送意图；返回请求 ID（移动类意图没有，返回空串），ErrorReply 用它对上被拒的意图。 */
  sendIntent(payload: KnownPayload): string;
  /** 订阅下行（技能的等待与被拒要看 CastStarted、ErrorReply）；模拟源没有下行，返回空取消函数。 */
  subscribeDownlink(listener: (message: DownlinkMessage) => void): () => void;
  /** 本地预测的纠偏阈值（毫米），取当前连接握手下发的值（DEC-2026-120②）；没有握手（模拟源、尚未连上）为 null。 */
  correctionThresholdMm(): number | null;
  /** 折线移动意图的路点数上限，取当前连接握手下发的 path_max_points（DEC-2026-129）；0 表示不限（模拟源、尚未连上也是 0）。 */
  pathMaxPoints(): number;
  /** 连接状态（调试对象用，P1-C14）：真实源取网络层状态，模拟源为 "simulated"。 */
  netStatus(): string;
  /** 只有模拟源支持：调整可见怪物数，用来看帧率。 */
  setMonsterCount?(n: number): void;
  dispose(): void;
}

export function createNetFeed(net: Pick<NetClient, "subscribeDownlink" | "sendIntent" | "getState">): WorldFeed {
  const store = createDefaultWorldStore();
  const off = bindWorldStore(net, store, () => performance.now());
  return {
    store,
    simulated: false,
    sendIntent: (payload) => net.sendIntent(payload),
    subscribeDownlink: (listener) => net.subscribeDownlink(listener),
    correctionThresholdMm: () => net.getState().params?.correctionThresholdMm ?? null,
    pathMaxPoints: () => net.getState().params?.pathMaxPoints ?? 0,
    netStatus: () => net.getState().status,
    dispose: off,
  };
}
