// 世界数据源：状态层 + 意图出口。真实源接网络层下行；模拟源（mock-feed.ts）只在没有服务端时给页面自查用。
import type { KnownPayload } from "../net/codec";
import type { NetClient } from "../net";
import { bindWorldStore, createDefaultWorldStore, type WorldStore } from "../state/world";

export interface WorldFeed {
  readonly store: WorldStore;
  /** 是否为本地模拟（调试面板据此标注）。 */
  readonly simulated: boolean;
  sendIntent(payload: KnownPayload): void;
  /** 只有模拟源支持：调整可见怪物数，用来看帧率。 */
  setMonsterCount?(n: number): void;
  dispose(): void;
}

export function createNetFeed(net: Pick<NetClient, "subscribeDownlink" | "sendIntent">): WorldFeed {
  const store = createDefaultWorldStore();
  const off = bindWorldStore(net, store, () => performance.now());
  return {
    store,
    simulated: false,
    sendIntent: (payload) => {
      net.sendIntent(payload);
    },
    dispose: off,
  };
}
