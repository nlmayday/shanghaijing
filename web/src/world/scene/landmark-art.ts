// 地标美术的纯计算（只影响画面）：标记 → 图、源图像素 → 逻辑像素、遮挡包围框。
// 图按资源 ID 记锚点与源图比例（render-config.json 的 landmarkArt）；标记的美术 ID 随烘焙标记下发（art_id，后端 f71bdb1a），只在 landmarkArtOf 一处读。
import config from "../render-config.json";
import type { BakedMarker, BakedProp } from "../predict/bake-types";
import type { Footprint } from "../sorting";

const MM_PER_M = 1000;
const LANDMARK_TYPE = "LANDMARK";
/** 叙事点摆件（w01 v3）：和地标一样画进排序层，但只在后端启用（enabled）后画。 */
const NARRATIVE_TYPE = "NARRATIVE";

const drawn = (m: BakedMarker): boolean => m.type === LANDMARK_TYPE || (m.type === NARRATIVE_TYPE && m.enabled);
/** 不透明阈值：alpha 超过它的像素算精灵的一部分（0–255）。 */
const OPAQUE_ALPHA = 16;

export interface ArtFit {
  /** 源图尺寸（像素）；资源包里的图可能被缩小，按它折算。 */
  readonly srcSizePx: readonly number[];
  /** 源图里脚底锚点的像素。 */
  readonly anchorPx: readonly number[];
  /** 源图地面每米的像素宽。 */
  readonly srcPxPerM: number;
  /** 接地阴影椭圆在地面上的半轴（米）。 */
  readonly shadowRadiiM?: readonly number[];
  /** 这张图的阴影透明度；没有用全局值。 */
  readonly shadowAlpha?: number;
}

export interface LandmarkPlan {
  /** 排序层里的条目 ID。 */
  readonly entryId: string;
  readonly markerId: string;
  readonly artId: string;
  /** 世界坐标（米）。 */
  readonly x: number;
  readonly y: number;
  readonly fit: ArtFit;
  /** 水平镜像（摆件的 mirror；地标恒为 false）。 */
  readonly mirror: boolean;
}

export interface PixelBounds {
  readonly minX: number;
  readonly maxX: number;
  readonly minY: number;
  readonly maxY: number;
}

const FITS: Readonly<Record<string, ArtFit>> = config.landmarkArt.byResource;

/** 标记用哪张图；没有图返回 null。后端在地图数据里加 art_id 后，改成读标记自带的字段，只动这里。 */
export function landmarkArtOf(marker: Pick<BakedMarker, "artId">): string | null {
  return marker.artId;
}

/** 资源 ID 到清单里的规格（后端 23aa4de8）；没有为 undefined。 */
export type FitLookup = (artId: string) => ArtFit | undefined;

/**
 * 要画的地标与摆件：LANDMARK 类型（不管 enabled）或已启用的 NARRATIVE 类型、有图的标记，加上烘焙摆件（props，后端 b6a77ec8）；
 * 图要有规格才画，规格先取清单，再退回 render-config。
 */
export function planLandmarks(markers: readonly BakedMarker[], fromManifest: FitLookup = () => undefined, props: readonly BakedProp[] = []): LandmarkPlan[] {
  const fitOf = (artId: string): ArtFit | undefined => fromManifest(artId) ?? FITS[artId];
  const fromMarkers = markers.flatMap((m) => {
    if (!drawn(m)) return [];
    const artId = landmarkArtOf(m);
    const fit = artId === null ? undefined : fitOf(artId);
    if (artId === null || fit === undefined) return [];
    return [{ entryId: `lm-${m.id}`, markerId: m.id, artId, x: m.xMm / MM_PER_M, y: m.yMm / MM_PER_M, fit, mirror: false }];
  });
  const fromProps = props.flatMap((p) => {
    const fit = fitOf(p.artId);
    if (fit === undefined) return [];
    return [{ entryId: `prop-${p.id}`, markerId: p.id, artId: p.artId, x: p.xMm / MM_PER_M, y: p.yMm / MM_PER_M, fit, mirror: p.mirror }];
  });
  return [...fromMarkers, ...fromProps];
}

/** 源图像素到逻辑像素的缩放：一米菱形宽（tileHalfWidthPx×2）÷ 源图每米像素。 */
export function artScale(fit: Pick<ArtFit, "srcPxPerM">): number {
  return (2 * config.tileHalfWidthPx) / fit.srcPxPerM;
}

/** 加载到的图宽 loadedWidthPx 与源图宽不同时（资源包缩小了），精灵缩放要乘上的折算系数。 */
export function loadedScale(fit: ArtFit, loadedWidthPx: number): number {
  return artScale(fit) * ((fit.srcSizePx[0] ?? loadedWidthPx) / loadedWidthPx);
}

/** 锚点在整张图里的比例位置（0–1）；与图被缩小无关，按源图尺寸算。 */
export function anchorFraction(fit: ArtFit): { x: number; y: number } {
  return { x: (fit.anchorPx[0] ?? 0) / (fit.srcSizePx[0] ?? 1), y: (fit.anchorPx[1] ?? 0) / (fit.srcSizePx[1] ?? 1) };
}

/** 把加载图上的像素范围折回源图像素。 */
export function boundsToSource(b: PixelBounds, fit: ArtFit, loadedWidthPx: number): PixelBounds {
  const r = (fit.srcSizePx[0] ?? loadedWidthPx) / loadedWidthPx;
  return { minX: b.minX * r, maxX: b.maxX * r, minY: b.minY * r, maxY: b.maxY * r };
}

/** 源图上的点相对脚底锚点的逻辑像素位置（屏幕 y 向下）。 */
export function texPointToLogical(fit: ArtFit, px: number, py: number): { sx: number; sy: number } {
  const k = artScale(fit);
  return { sx: (px - (fit.anchorPx[0] ?? 0)) * k, sy: (py - (fit.anchorPx[1] ?? 0)) * k };
}

/** RGBA 像素里 alpha 超过阈值的范围；全透明为 null。 */
export function opaqueBounds(rgba: ArrayLike<number>, width: number, height: number): PixelBounds | null {
  let minX = width;
  let maxX = -1;
  let minY = height;
  let maxY = -1;
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      if ((rgba[(y * width + x) * 4 + 3] ?? 0) <= OPAQUE_ALPHA) continue;
      if (x < minX) minX = x;
      if (x > maxX) maxX = x;
      if (y < minY) minY = y;
      if (y > maxY) maxY = y;
    }
  }
  return maxX < 0 ? null : { minX, maxX, minY, maxY };
}

/** 遮挡包围框（逻辑像素）：向上到最高不透明行，左右取离锚点更远的一侧。 */
export function artFootprint(at: { readonly x: number; readonly y: number }, fit: ArtFit, bounds: PixelBounds): Footprint {
  const k = artScale(fit);
  const ax = fit.anchorPx[0] ?? 0;
  const ay = fit.anchorPx[1] ?? 0;
  return {
    x: at.x,
    y: at.y,
    halfWidthPx: Math.max(ax - bounds.minX, bounds.maxX - ax) * k,
    heightPx: Math.max(0, ay - bounds.minY) * k,
  };
}
