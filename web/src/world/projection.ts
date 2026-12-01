// 2:1 等距投影（docs/architecture/world-projection.md）：x 向东、y 向北、原点在西南角，镜头从西南看向东北。
// 屏幕坐标是基准缩放（844×390）下的逻辑像素，屏幕 y 向下。
import { ACTIVE_FRAME } from "./camera-frame";
import config from "./render-config.json";

const HW = config.tileHalfWidthPx;
const HH = config.tileHalfHeightPx;
const ZP = config.metreHeightPx;

export interface WorldPoint {
  readonly x: number;
  readonly y: number;
  readonly z?: number;
}

export interface ScreenPoint {
  readonly sx: number;
  readonly sy: number;
}

const clean = (n: number): number => (n === 0 ? 0 : n);

export function worldToScreen(p: WorldPoint): ScreenPoint {
  return { sx: clean((p.x - p.y) * HW), sy: clean(-(p.x + p.y) * HH - (p.z ?? 0) * ZP) };
}

/** 屏幕点反算到高度 z 的水平面上。 */
export function screenToWorld(sx: number, sy: number, z = 0): { x: number; y: number } {
  const diff = sx / HW; // x − y
  const sum = -(sy + z * ZP) / HH; // x + y
  return { x: clean((sum + diff) / 2), y: clean((sum - diff) / 2) };
}

/** 世界里半径 r 米的圆投影后的椭圆半轴（像素）。 */
export function worldCircleRadiiPx(r: number): { rx: number; ry: number } {
  return { rx: r * HW * Math.SQRT2, ry: r * HH * Math.SQRT2 };
}

/** 世界画面的逻辑画框（PC 镜头预设，camera-frame.ts）。 */
export const BASE_VIEWPORT = ACTIVE_FRAME;
