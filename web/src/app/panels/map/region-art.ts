// 手绘区域底图（总指挥 2026-12-29）：按地图查底图资源与它在小地图坐标里的位置。只影响画面。
import config from "./region-art.json";

export interface RegionArtSpec {
  readonly id: string;
  readonly pxPerM: number;
  readonly originPx: readonly [number, number];
  readonly sizePx: readonly [number, number];
}

/** 小地图坐标（米；x 向东，y 向下、0 在北边）里的矩形。 */
export interface ArtRect {
  readonly x: number;
  readonly y: number;
  readonly width: number;
  readonly height: number;
}

const MAPS: Readonly<Record<string, RegionArtSpec>> = config.maps as unknown as Record<string, RegionArtSpec>;

/** 这张图的区域底图；没有为 null（照旧画地表色块）。 */
export function regionArtOf(mapId: string): RegionArtSpec | null {
  return MAPS[mapId] ?? null;
}

/** 整张底图在小地图坐标里的位置：地图西北角对齐原点像素，宽高按每米像素换算。 */
export function artRectOf(spec: RegionArtSpec): ArtRect {
  const k = spec.pxPerM;
  return { x: -spec.originPx[0] / k, y: -spec.originPx[1] / k, width: spec.sizePx[0] / k, height: spec.sizePx[1] / k };
}
