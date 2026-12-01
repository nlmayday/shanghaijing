// 程序化技能特效的姿态（P1 v0.1）：纯函数，PixiJS 舞台按它画剑光弧、扇形剑气、冲刺拖尾、蓄力、落地冲击与剑影环绕。
const FULL_TURN = Math.PI * 2;
/** 剑光弧：刀头在前段扫完，刀尾随后跟上。 */
const ARC_HEAD_SPAN = 0.45;
const ARC_TAIL_DELAY = 0.15;
const ARC_FADE_START = 0.5;
/** 相邻冲击环的进度间隔。 */
const RING_STAGGER = 0.18;

export type EffectPhase = { readonly phase: "pending" } | { readonly phase: "live"; readonly t: number } | { readonly phase: "done" };

/** 延迟 delayMs 后开始、持续 durationMs 的特效在 elapsedMs 时的阶段。 */
export function effectPhase(elapsedMs: number, delayMs: number, durationMs: number): EffectPhase {
  if (durationMs <= 0) return { phase: "done" };
  if (elapsedMs < delayMs) return { phase: "pending" };
  const t = (elapsedMs - delayMs) / durationMs;
  return t >= 1 ? { phase: "done" } : { phase: "live", t };
}

const easeOut = (t: number): number => 1 - (1 - t) * (1 - t);

export interface ArcSweep {
  /** 刀头、刀尾在弧上的位置（0 起点、1 终点）。 */
  readonly head: number;
  readonly tail: number;
  readonly alpha: number;
}

export function arcSweep(t: number): ArcSweep {
  const head = easeOut(Math.min(1, t / ARC_HEAD_SPAN));
  const tail = easeOut(Math.max(0, Math.min(1, (t - ARC_TAIL_DELAY) / (1 - ARC_TAIL_DELAY))));
  const alpha = t < ARC_FADE_START ? 1 : 1 - (t - ARC_FADE_START) / (1 - ARC_FADE_START);
  return { head, tail: Math.min(tail, head), alpha: Math.max(0, alpha) };
}

/** 第 i 把剑（共 count 把）在 elapsedMs 时的角度（弧度），periodMs 转一圈。 */
export function orbitAngle(i: number, count: number, elapsedMs: number, periodMs: number): number {
  const spin = periodMs > 0 ? (FULL_TURN * elapsedMs) / periodMs : 0;
  return (FULL_TURN * i) / Math.max(1, count) + spin;
}

export interface Ring {
  /** 0 到 1，乘半径得到环的大小。 */
  readonly scale: number;
  readonly alpha: number;
}

/** 落地冲击的几道环：第 0 道最先出发、最大；每道由内向外扩散并渐隐。 */
export function shockRings(t: number, count: number): readonly Ring[] {
  return Array.from({ length: count }, (_, i) => {
    const local = Math.max(0, Math.min(1, (t - i * RING_STAGGER) / (1 - i * RING_STAGGER)));
    return { scale: easeOut(local), alpha: local <= 0 ? 0 : (1 - local) * (1 - i / (count + 1)) };
  });
}
