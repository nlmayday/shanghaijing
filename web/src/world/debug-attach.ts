// 把只读调试对象挂到 window.__shjDebug（P1-C14 e2e 用）。只在开发与 devhost 构建里调用（session.ts 用
// __SHJ_DEV_PAGES__ 判断，正式构建里这段连同本文件被摇掉）；世界会话销毁时摘下。
import { createDebugProbe, type DebugProbe, type ProbeCorrection, type ProbeOverlays, type ProbeSend } from "./debug-probe";
import type { WorldFeed } from "./feed";
import { castActionLog } from "./scene/cast-action-log";

declare global {
  interface Window {
    __shjDebug?: DebugProbe;
  }
}

/** 当前活着的调试对象，按挂载先后；window 上始终是最后挂的那个（StrictMode 下会有两个会话交错建拆）。 */
const live: DebugProbe[] = [];

function publish(): void {
  const last = live[live.length - 1];
  if (last === undefined) delete window.__shjDebug;
  else window.__shjDebug = last;
}

export interface ProbeExtras {
  readonly corrections?: () => readonly ProbeCorrection[];
  readonly sends?: () => readonly ProbeSend[];
  readonly predicted?: () => { readonly x: number; readonly y: number } | null;
  readonly overlays?: () => ProbeOverlays;
  readonly screenAt?: (x: number, y: number) => { readonly x: number; readonly y: number };
}

export function attachDebugProbe(feed: WorldFeed, extras: ProbeExtras = {}): () => void {
  const probe = createDebugProbe({
    self: () => feed.store.get().self,
    entities: () => feed.store.get().entities,
    net: () => feed.netStatus(),
    castActions: () => castActionLog.entries(),
    ...extras,
  });
  const off = feed.subscribeDownlink((m) => {
    const { payload, serverTick } = m.envelope;
    if (payload.case !== "worldTickUpdate") return;
    for (const ev of payload.value.events) {
      if (ev.event.case === "entityDied") probe.recordDeath(ev.event.value.entityId, Number(serverTick));
      else if (ev.event.case === "resourceSync") {
        const r = ev.event.value;
        probe.recordResource({ tick: Number(serverTick), entityId: r.entityId, hp: Number(r.hp), mp: Number(r.mp), mpMax: Number(r.mpMax) });
      } else if (ev.event.case === "effectApplied") {
        const fx = ev.event.value.effect;
        if (fx !== undefined) probe.recordEffect({ tick: Number(serverTick), targetId: fx.targetEntityId, statusId: fx.statusId, sourceSkillId: ev.event.value.sourceSkillId, expiresAtUnixMs: Number(fx.expiresAtUnixMs) });
      } else if (ev.event.case === "damageDealt") {
        const d = ev.event.value;
        probe.recordHit({ tick: Number(serverTick), sourceId: d.sourceEntityId, targetId: d.targetEntityId, hpDamage: Number(d.hpDamage), lethal: d.lethal, skillId: d.skillId, effectId: d.effectId, damageType: d.damageType });
      }
    }
  });
  live.push(probe);
  publish();
  return () => {
    off();
    const i = live.indexOf(probe);
    if (i >= 0) live.splice(i, 1);
    publish();
  };
}
