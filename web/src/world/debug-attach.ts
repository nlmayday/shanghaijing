// 把只读调试对象挂到 window.__shjDebug（P1-C14 e2e 用）。只在开发与 devhost 构建里调用（session.ts 用
// __SHJ_DEV_PAGES__ 判断，正式构建里这段连同本文件被摇掉）；世界会话销毁时摘下。
import { createDebugProbe, type DebugProbe } from "./debug-probe";
import type { WorldFeed } from "./feed";

declare global {
  interface Window {
    __shjDebug?: DebugProbe;
  }
}

export function attachDebugProbe(feed: WorldFeed): () => void {
  const probe = createDebugProbe({
    self: () => feed.store.get().self,
    entities: () => feed.store.get().entities,
    net: () => feed.netStatus(),
  });
  const off = feed.subscribeDownlink((m) => {
    const { payload, serverTick } = m.envelope;
    if (payload.case !== "worldTickUpdate") return;
    for (const ev of payload.value.events) {
      if (ev.event.case === "entityDied") probe.recordDeath(ev.event.value.entityId, Number(serverTick));
    }
  });
  window.__shjDebug = probe;
  return () => {
    off();
    if (window.__shjDebug === probe) delete window.__shjDebug;
  };
}
