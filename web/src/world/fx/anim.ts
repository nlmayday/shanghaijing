// 表现动画的姿态函数：纯函数，PixiJS 舞台与受击反馈共用，参数全取 fx-config.json。
import config from "./fx-config.json";

const MS_PER_S = 1000;
const FULL_TURN = Math.PI * 2;
const START_SCALE = 0.4;
const WHITE_HOLD_GAIN = 2;

export type HitStrength = "light" | "heavy";

export interface FlashPose {
  readonly scale: number;
  readonly alpha: number;
}

/** 命中闪光：由小变大并渐隐；到时返回 null。 */
export function flashPose(elapsedMs: number, durationMs: number): FlashPose | null {
  if (durationMs <= 0 || elapsedMs >= durationMs) return null;
  const t = Math.max(0, elapsedMs) / durationMs;
  return { scale: START_SCALE + (1 - START_SCALE) * t, alpha: 1 - t };
}

export interface ProjectilePose {
  /** 沿路径的进度 0 到 1。 */
  readonly t: number;
  readonly alpha: number;
}

export function projectilePose(elapsedMs: number, durationMs: number): ProjectilePose | null {
  if (durationMs <= 0 || elapsedMs >= durationMs) return null;
  return { t: Math.max(0, elapsedMs) / durationMs, alpha: 1 };
}

export interface ZonePose {
  /** 0 到 1 的脉动相位。 */
  readonly pulse: number;
  readonly alpha: number;
}

/** 持续区域：边缘脉动，临近结束渐隐。 */
export function zonePose(elapsedMs: number, durationMs: number): ZonePose | null {
  if (durationMs <= 0 || elapsedMs >= durationMs) return null;
  const pulse = 0.5 + 0.5 * Math.cos((FULL_TURN * elapsedMs) / config.zonePulseMs);
  const fade = Math.min(1, (durationMs - elapsedMs) / config.zoneFadeMs);
  return { pulse, alpha: config.zoneAlpha * fade };
}

export interface HitReactPose {
  /** 向白色混合的比例 0 到 1。 */
  readonly white: number;
  /** 水平抖动（基准像素）。 */
  readonly dxPx: number;
}

/** 受击反馈：目标闪白并左右抖动，两者各自按配置时长衰减；都结束返回 null。 */
export function hitReactPose(elapsedMs: number, strength: HitStrength): HitReactPose | null {
  const c = config.hitReact[strength];
  const t = Math.max(0, elapsedMs);
  if (t >= c.whiteMs && t >= c.shakeMs) return null;
  // 前段保持满白，再衰减，这样一帧闪白也看得清。
  const white = t < c.whiteMs ? c.whitePeak * Math.min(1, (1 - t / c.whiteMs) * WHITE_HOLD_GAIN) : 0;
  const dxPx = t < c.shakeMs ? c.shakePx * (1 - t / c.shakeMs) * Math.cos((FULL_TURN * c.shakeHz * t) / MS_PER_S) : 0;
  return { white, dxPx };
}
