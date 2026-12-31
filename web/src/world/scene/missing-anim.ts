// 图集里找不到服务端指定的出招动作（CastStarted.anim）时的告警（总指挥 2026-12-31）：开发构建里每个“精灵 + 动作名”只报一次，
// 正式构建不报；画面照样退回 attack。精灵资源 ID 里带怪物模板（MON_<模板>_…）。
export type MissingAnimSink = (resourceId: string, anim: string) => void;

export function createMissingAnimWarner(enabled: boolean, sink: MissingAnimSink): (resourceId: string, anim: string) => void {
  const seen = new Set<string>();
  return (resourceId, anim) => {
    if (!enabled) return;
    const key = `${resourceId}|${anim}`;
    if (seen.has(key)) return;
    seen.add(key);
    sink(resourceId, anim);
  };
}

export const warnMissingAnim = createMissingAnimWarner(__SHJ_DEV_PAGES__, (id, anim) => console.warn(`[sprites] ${id} has no action ${anim}, falling back to attack`));
