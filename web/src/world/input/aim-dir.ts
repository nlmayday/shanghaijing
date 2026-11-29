// 技能拖拽的屏幕向量换成世界方向：等距投影是线性的，向量直接反算到地面再归一化即可。
import { screenToWorld } from "../projection";

/** 屏幕像素向量 → 世界（x 东、y 北）单位方向；零向量返回 null。 */
export function worldDirOf(dxPx: number, dyPx: number): { x: number; y: number } | null {
  const w = screenToWorld(dxPx, dyPx, 0);
  const len = Math.hypot(w.x, w.y);
  return len === 0 ? null : { x: w.x / len, y: w.y / len };
}
