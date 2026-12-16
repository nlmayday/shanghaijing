// 序列帧图集的实际身体框（P2-C21 遮挡修正，总指挥 2026-12-16 选法 1）：图集格子带大量透明留白，
// 遮挡变半透明要按每帧不透明像素的包围框判断，不能按整格。加载图集时扫一次像素算好，之后只查表。纯计算，不碰 PixiJS。
import type { FrameRect } from "./flare-sprite";

/** 格子内的不透明包围框（相对格子左上角，right、bottom 为开区间）。 */
export interface BodyBox {
  readonly left: number;
  readonly top: number;
  readonly right: number;
  readonly bottom: number;
}

/** 低于这个透明度的像素（描边外的抗锯齿残留）不算身体。 */
const MIN_ALPHA = 16;

export const frameKey = (rect: FrameRect): string => `${rect[0]}:${rect[1]}`;

/** RGBA 像素（整张图集，宽 sheetWidth）里这一格的不透明包围框；全透明返回 null。 */
export function opaqueBox(data: Uint8ClampedArray, sheetWidth: number, rect: FrameRect): BodyBox | null {
  const [x0, y0, w, h] = rect;
  let left = w;
  let top = h;
  let right = -1;
  let bottom = -1;
  for (let y = 0; y < h; y += 1) {
    let i = ((y0 + y) * sheetWidth + x0) * 4 + 3;
    for (let x = 0; x < w; x += 1, i += 4) {
      if ((data[i] ?? 0) < MIN_ALPHA) continue;
      if (x < left) left = x;
      if (x > right) right = x;
      if (y < top) top = y;
      bottom = y;
    }
  }
  return right < 0 ? null : { left, top, right: right + 1, bottom: bottom + 1 };
}

/** 一次算好用到的各帧（同一格只算一次），按 frameKey 查。 */
export function bodyBoxes(data: Uint8ClampedArray, sheetWidth: number, rects: Iterable<FrameRect>): Map<string, BodyBox | null> {
  const out = new Map<string, BodyBox | null>();
  for (const rect of rects) {
    const key = frameKey(rect);
    if (!out.has(key)) out.set(key, opaqueBox(data, sheetWidth, rect));
  }
  return out;
}

/** 身体框换成遮挡用的范围（基准像素）：左右取离锚点远的一侧，高取锚点以上，乘显示比例 k。 */
export function bodyExtent(box: BodyBox, rect: FrameRect, k: number): { readonly halfWidthPx: number; readonly heightPx: number } {
  const [, , , , ax, ay] = rect;
  return { halfWidthPx: Math.max(ax - box.left, box.right - ax, 0) * k, heightPx: Math.max(ay - box.top, 0) * k };
}
