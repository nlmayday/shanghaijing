// 视口与镜头。世界画面铺满整个窗口（总指挥 2026-12-02，用户试玩意见：不留黑边）：纵向视野按当前镜头档位固定，
// 横向随窗口宽高比放宽，21:9 封顶（camera-frame.ts 的 visibleFrame）。同一宽高比下窗口大小只改清晰度，不改看到的范围。
import { activeFrame, visibleFrame, type CameraFrame } from "./camera-frame";
import { screenToWorld, worldToScreen, type WorldPoint } from "./projection";

export interface ViewTransform {
  /** 逻辑像素到窗口像素的缩放。 */
  readonly scale: number;
  /** 世界画面在窗口里的大小与左上角。 */
  readonly viewW: number;
  readonly viewH: number;
  readonly offsetX: number;
  readonly offsetY: number;
}

/** 画框取当前镜头档位（camera-frame.ts，运行中可换），按窗口宽高比得出实际显示范围，铺满整个窗口。 */
export function viewTransform(width: number, height: number): ViewTransform {
  const shown = visibleFrame(width, height);
  return { scale: width / shown.width, viewW: width, viewH: height, offsetX: 0, offsetY: 0 };
}

export interface MapSize {
  readonly width: number;
  readonly height: number;
}

export interface CameraPos {
  readonly x: number;
  readonly y: number;
}

/** 视野矩形四角离镜头中心在世界 x、y 上的最大偏移（米）。按画框缓存：每帧调用不重算，换档后重算一次。 */
let extentCache: { readonly frame: CameraFrame; readonly extent: number } | null = null;
function extentOf(frame: CameraFrame): number {
  if (extentCache !== null && extentCache.frame.width === frame.width && extentCache.frame.height === frame.height) return extentCache.extent;
  const corner = screenToWorld(frame.width / 2, -frame.height / 2, 0);
  extentCache = { frame, extent: Math.max(Math.abs(corner.x), Math.abs(corner.y)) };
  return extentCache.extent;
}

function clampAxis(v: number, size: number, extent: number): number {
  if (size <= extent * 2) return size / 2;
  return Math.min(size - extent, Math.max(extent, v));
}

/**
 * 镜头跟随目标，在地图边界处被夹住：视野四角都不超出地图。
 * zoom 是场景镜头系数（world-projection.md §2，默认 1，小于 1 表示拉远、看到的范围按 1/zoom 放大）。
 */
export function clampCamera(map: MapSize, target: WorldPoint, zoom = 1, shown: CameraFrame = activeFrame()): CameraPos {
  const extent = extentOf(shown) / zoom;
  return { x: clampAxis(target.x, map.width, extent), y: clampAxis(target.y, map.height, extent) };
}

/**
 * 窗口里世界画面四角对应的世界坐标（地面），顺序：左上、右上、右下、左下。
 * 用与渲染相同的原点与缩放反算，所以能检验“窗口变大不多显示世界”。
 */
export function visibleWorldCorners(cam: CameraPos, view: ViewTransform, zoom = 1): { x: number; y: number }[] {
  const origin = worldOrigin(cam, view, zoom);
  const { offsetX: l, offsetY: t, viewW: w, viewH: h } = view;
  const scale = view.scale * zoom;
  return [
    [l, t],
    [l + w, t],
    [l + w, t + h],
    [l, t + h],
  ].map(([px = 0, py = 0]) => screenToWorld((px - origin.x) / scale, (py - origin.y) / scale, 0));
}

/** 世界容器的位置：让镜头点落在世界画面正中（窗口像素）。 */
export function worldOrigin(cam: CameraPos, view: ViewTransform, zoom = 1): { x: number; y: number } {
  const c = worldToScreen(cam);
  const scale = view.scale * zoom;
  return {
    x: view.offsetX + view.viewW / 2 - c.sx * scale,
    y: view.offsetY + view.viewH / 2 - c.sy * scale,
  };
}
