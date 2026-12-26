// 怪物死亡表现（总指挥 2026-12-26 手感裁定③）：还没有死亡动作帧，先用程序做——前 fallMs 朝背离击杀者的一侧倒下，
// 之后到 totalMs 淡出到全透明。只影响画面；生死照旧只来自服务端。
import fxConfig from "./fx-config.json";

export const DEATH_FEEL = { fallMs: fxConfig.death.fallMs, totalMs: fxConfig.death.totalMs, fallTilt: fxConfig.death.fallTiltRad } as const;

export interface DeathPose {
  /** 倾倒角（弧度，正向右倒）。 */
  readonly tilt: number;
  readonly alpha: number;
  readonly done: boolean;
}

/** elapsedMs：死后经过的毫秒；side：-1 向左倒，1 向右倒。 */
export function deathPose(elapsedMs: number, side: -1 | 1): DeathPose {
  const t = Math.max(0, elapsedMs);
  const fall = Math.min(1, t / DEATH_FEEL.fallMs);
  // 倒下先慢后快（像失去支撑），停在最大角度。
  const tilt = side * DEATH_FEEL.fallTilt * fall * fall;
  if (t <= DEATH_FEEL.fallMs) return { tilt, alpha: 1, done: false };
  const fade = Math.min(1, (t - DEATH_FEEL.fallMs) / (DEATH_FEEL.totalMs - DEATH_FEEL.fallMs));
  return { tilt, alpha: 1 - fade, done: fade >= 1 };
}
