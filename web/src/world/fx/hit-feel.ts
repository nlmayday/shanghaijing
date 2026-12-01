// 打击感（P1 v0.1）：顿帧、震屏、受击后仰的参数选择与姿态，纯函数，参数全取 fx-config.json 的 feel。
// 只作用于表现层：顿帧冻结的是动画与他人插值的显示时间，状态层、预测与网络照常走。
import type { HitStrength } from "./anim";
import config from "./fx-config.json";

const feel = config.feel;
const MS_PER_S = 1000;
const FULL_TURN = Math.PI * 2;
const DEG = Math.PI / 180;
/** 推开占后仰总时长的前段比例，之后回位。 */
const PUSH_SPAN = 0.25;
/** 震屏纵向相位错开，免得只沿一条斜线抖。 */
const SHAKE_Y_PHASE = 1.7;
const SHAKE_Y_GAIN = 0.6;

export interface ShakeSpec {
  readonly px: number;
  readonly ms: number;
  readonly hz: number;
}

export interface HitFeel {
  readonly hitstopMs: number;
  readonly knockbackPx: number;
  readonly knockbackMs: number;
  readonly tiltRad: number;
  readonly shakePx: number;
  readonly shake: ShakeSpec;
}

/** 档位（S07 的轻/重受击档位，没有就按暴击与重击键）→ 参数。顿帧只在自己参与时，震屏只在自己参与的暴击。 */
export function hitFeel(strength: HitStrength, critical: boolean, involvesSelf: boolean): HitFeel {
  const tier = feel[strength];
  const shakePx = involvesSelf && critical ? feel.critShake.px : 0;
  return {
    hitstopMs: involvesSelf ? Math.min(tier.hitstopMs, feel.maxHitstopMs) : 0,
    knockbackPx: tier.knockbackPx,
    knockbackMs: tier.knockbackMs,
    tiltRad: tier.tiltDeg * DEG,
    shakePx,
    shake: { ...feel.critShake, px: shakePx },
  };
}

export interface HitstopClock {
  /** 从 nowMs 起冻结 durMs（与正在进行的冻结取较晚的结束，累计不超过上限）。 */
  freeze(nowMs: number, durMs: number): void;
  /** 真实时间 → 表现时间：冻结时停住，之后按追回速率追上真实时间，从不倒退。 */
  at(nowMs: number): number;
}

export function createHitstopClock(): HitstopClock {
  let lag = 0;
  let last: number | null = null;
  let frozenFrom = Number.NEGATIVE_INFINITY;
  let frozenUntil = Number.NEGATIVE_INFINITY;
  return {
    freeze(nowMs, durMs) {
      if (durMs <= 0) return;
      if (nowMs >= frozenUntil) frozenFrom = nowMs;
      frozenUntil = Math.min(Math.max(frozenUntil, nowMs + durMs), frozenFrom + feel.maxHitstopMs);
    },
    at(nowMs) {
      const from = last ?? nowMs;
      last = Math.max(from, nowMs);
      // 这段真实时间分成冻结前、冻结中、冻结后三段，依次追回、累积、追回。
      const pre = Math.max(0, Math.min(nowMs, frozenFrom) - from);
      const frozen = Math.max(0, Math.min(nowMs, frozenUntil) - Math.max(from, frozenFrom));
      const post = Math.max(0, nowMs - from - pre - frozen);
      lag = Math.max(0, lag - pre * feel.catchUpRate) + frozen;
      lag = Math.max(0, lag - post * feel.catchUpRate);
      return nowMs - lag;
    },
  };
}

/** 震屏偏移（窗口像素），幅度线性衰减；到时返回 null。 */
export function shakeOffset(elapsedMs: number, s: ShakeSpec): { dx: number; dy: number } | null {
  if (s.px <= 0 || elapsedMs >= s.ms) return null;
  const t = Math.max(0, elapsedMs);
  const amp = s.px * (1 - t / s.ms);
  const phase = (FULL_TURN * s.hz * t) / MS_PER_S;
  return { dx: amp * Math.sin(phase), dy: amp * SHAKE_Y_GAIN * Math.sin(phase * SHAKE_Y_PHASE) };
}

/** 受击后仰：push 是沿受击方向的表现位移（像素），tilt 是后仰角；先推开再回位，到时返回 null。 */
export function knockbackPose(elapsedMs: number, f: HitFeel): { push: number; tilt: number } | null {
  if (f.knockbackMs <= 0 || elapsedMs >= f.knockbackMs) return null;
  const t = Math.max(0, elapsedMs) / f.knockbackMs;
  const k = t < PUSH_SPAN ? Math.sin((t / PUSH_SPAN) * (Math.PI / 2)) : 1 - (t - PUSH_SPAN) / (1 - PUSH_SPAN);
  const eased = t < PUSH_SPAN ? k : k * k;
  return { push: f.knockbackPx * eased, tilt: f.tiltRad * eased };
}
