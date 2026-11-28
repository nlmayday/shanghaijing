// 遮挡排序（world-projection.md §3；02_requirements/09 §3.3）：单位、地标、掉落按脚底位置排序，
// 屏幕 y 大的（离镜头近的）画在上面，相同时按 ID。被高大地物挡住的单位要显示轮廓。
import { worldToScreen } from "./projection";

export interface Sortable {
  readonly id: string;
  readonly x: number;
  readonly y: number;
}

/** 脚底投影的屏幕 y。 */
export function footKey(p: { readonly x: number; readonly y: number }): number {
  return worldToScreen({ x: p.x, y: p.y }).sy;
}

/** 返回排好序的新数组，不改输入。 */
export function sortByFoot<T extends Sortable>(items: readonly T[]): T[] {
  const keyed = items.map((item) => ({ item, key: footKey(item) }));
  keyed.sort((a, b) => a.key - b.key || (a.item.id < b.item.id ? -1 : a.item.id > b.item.id ? 1 : 0));
  return keyed.map((k) => k.item);
}

/** 画面上的竖直包围框：脚底在世界 (x,y)，左右各 halfWidthPx，向上 heightPx（基准像素）。 */
export interface Footprint {
  readonly x: number;
  readonly y: number;
  readonly halfWidthPx: number;
  readonly heightPx: number;
}

function overlaps(a: Footprint, b: Footprint): boolean {
  const pa = worldToScreen(a);
  const pb = worldToScreen(b);
  const dx = Math.abs(pa.sx - pb.sx);
  const xOverlap = dx < a.halfWidthPx + b.halfWidthPx;
  const yOverlap = pa.sy - a.heightPx < pb.sy && pb.sy - b.heightPx < pa.sy;
  return xOverlap && yOverlap;
}

/** 单位是否被某个画在它前面（脚底更靠近镜头）的地物挡住，需要显示轮廓。 */
export function needsOutline(unit: Footprint, occluders: readonly Footprint[]): boolean {
  const unitKey = footKey(unit);
  return occluders.some((o) => footKey(o) > unitKey && overlaps(unit, o));
}
