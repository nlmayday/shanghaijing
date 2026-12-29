// 减速区的点阵纹理（总指挥 2026-12-29：减速区用另一种纹理，与敌方斜纹区分，不只靠颜色）。纯函数。
// 点固定在屏幕网格上（行距为间距，隔行错开半格），区域移动或缩放时纹路不跳；只取多边形内的点（奇偶规则）。
import type { ScreenPt } from "./hatch";

function inside(polygon: readonly ScreenPt[], x: number, y: number): boolean {
  let hit = false;
  for (let i = 0, j = polygon.length - 1; i < polygon.length; j = i++) {
    const a = polygon[i];
    const b = polygon[j];
    if (!a || !b) continue;
    if (a.sy > y !== b.sy > y && x < ((b.sx - a.sx) * (y - a.sy)) / (b.sy - a.sy) + a.sx) hit = !hit;
  }
  return hit;
}

export function dotPoints(polygon: readonly ScreenPt[], spacing: number): ScreenPt[] {
  if (!(spacing > 0) || polygon.length < 3) return [];
  const xs = polygon.map((p) => p.sx);
  const ys = polygon.map((p) => p.sy);
  const out: ScreenPt[] = [];
  for (let row = Math.ceil(Math.min(...ys) / spacing); row * spacing <= Math.max(...ys); row++) {
    const y = row * spacing;
    const shift = row % 2 === 0 ? spacing / 2 : 0;
    for (let x = Math.floor(Math.min(...xs) / spacing) * spacing + shift; x <= Math.max(...xs); x += spacing) {
      if (inside(polygon, x, y)) out.push({ sx: x, sy: y });
    }
  }
  return out;
}
