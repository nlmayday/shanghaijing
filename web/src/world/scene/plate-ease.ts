// 名字条错开的缓动（总指挥 2026-12-26 手感裁定⑥）：击杀时被打死的怪名字条消失，其余名字条的错开量瞬间重排，
// 整块落下一个名字条高，看上去像画面跳了一下。显示值按时间常数 plateEaseMs 指数逼近目标，新出现的直接落位。只影响画面。
import config from "../render-config.json";

export interface PlateEase {
  /** 推进一帧，返回这一帧该显示的错开量。 */
  step(id: bigint, target: number, nowMs: number): number;
  /** 只保留这些名字条的记录（其余已离开）。 */
  retain(ids: ReadonlySet<bigint>): void;
}

export function createPlateEase(): PlateEase {
  const shown = new Map<bigint, { value: number; atMs: number }>();
  return {
    step(id, target, nowMs) {
      const prev = shown.get(id);
      if (prev === undefined) {
        shown.set(id, { value: target, atMs: nowMs });
        return target;
      }
      const dt = Math.max(0, nowMs - prev.atMs);
      const k = 1 - Math.exp(-dt / config.plateEaseMs);
      const raw = prev.value + (target - prev.value) * k;
      const value = Math.abs(target - raw) < 0.5 ? target : raw;
      prev.value = value;
      prev.atMs = nowMs;
      return value;
    },
    retain(ids) {
      for (const id of shown.keys()) if (!ids.has(id)) shown.delete(id);
    },
  };
}
