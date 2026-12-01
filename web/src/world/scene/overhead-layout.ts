// 头顶布局（纯函数）：名字与血条的位置，以及伤害数字的起点与连续数字的错开。
// 数字从名字顶部之上起跳；同一目标短时间内的多个数字按序号横向交替、纵向逐级抬高，不压名字与血条。
import { worldToScreen } from "../projection";
import config from "../render-config.json";

const cfg = config.damageNumbers;
/** 身体顶部（1.75 米）在脚底之上的像素。 */
export const BODY_HEIGHT_PX = -worldToScreen({ x: 0, y: 0, z: 1.75 }).sy;
/** 血条顶边相对脚底的 y（负为向上）。 */
export const HP_BAR_TOP_Y = -BODY_HEIGHT_PX - config.overheadGapPx - config.hpBarHeightPx;
/** 名字文字底边相对脚底的 y。 */
export const NAME_BOTTOM_Y = HP_BAR_TOP_Y - config.overheadGapPx;

/** 名字顶部相对脚底的 y（负为向上）。 */
export function overheadTopPx(): number {
  return NAME_BOTTOM_Y - config.labelFontPx;
}

/** 数字底边的屏幕 y：脚底 y 加上名字顶部，再抬高一个间隙。 */
export function floaterOriginY(footSy: number): number {
  return footSy + overheadTopPx() - cfg.aboveOverheadGapPx;
}

export interface StackOffset {
  readonly dx: number;
  readonly dy: number;
}

/** 第 seq 个数字相对起点的偏移：纵向逐个抬高；横向按 0、+1、-1、+2、-2… 个步长交替，在 stackColumns 列内循环。 */
export function floaterOffset(seq: number): StackOffset {
  if (seq <= 0) return { dx: 0, dy: 0 };
  const col = seq % cfg.stackColumns;
  const step = Math.ceil(col / 2);
  const side = col % 2 === 1 ? 1 : -1;
  return { dx: side * step * cfg.stackStepXPx, dy: -seq * cfg.stackStepYPx };
}

export interface StackTracker {
  /** 取目标的下一个序号；距该目标上一个数字超过窗口则从 0 重新开始。 */
  next(targetId: bigint, nowMs: number): number;
}

export function createStackTracker(windowMs: number): StackTracker {
  const last = new Map<bigint, { seq: number; atMs: number }>();
  return {
    next(targetId, nowMs) {
      const prev = last.get(targetId);
      const seq = prev && nowMs - prev.atMs <= windowMs ? prev.seq + 1 : 0;
      last.set(targetId, { seq, atMs: nowMs });
      if (last.size > cfg.maxActive) for (const [id, v] of last) if (nowMs - v.atMs > windowMs) last.delete(id);
      return seq;
    },
  };
}
