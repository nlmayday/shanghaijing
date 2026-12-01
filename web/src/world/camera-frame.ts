// PC 镜头画框（2026-12-01 用户决定 PC 优先）：世界画面是固定大小的 16:9 逻辑画框，
// 横向看到多少米由预设决定；窗口只整体缩放这个画框，窗口变大不多显示世界（world-projection.md §2）。
// 只改画面，不动投影常量与服务端可见范围。
import config from "./render-config.json";

export const CAMERA_PRESETS = config.cameraPresets;
export type CameraPreset = keyof typeof CAMERA_PRESETS;

/** 屏幕水平方向一米对应的逻辑像素：x − y 增加 1 米屏幕 x 走 2×半宽，沿屏幕方向是 √2 米。 */
const ACROSS_PX_PER_M = config.tileHalfWidthPx * Math.SQRT2;

export interface CameraFrame {
  readonly width: number;
  readonly height: number;
}

export function cameraFrame(preset: CameraPreset): CameraFrame {
  const width = CAMERA_PRESETS[preset].metersAcross * ACROSS_PX_PER_M;
  return { width, height: (width * config.cameraAspect.height) / config.cameraAspect.width };
}

const isPreset = (v: string | null): v is CameraPreset => v !== null && Object.hasOwn(CAMERA_PRESETS, v);

/** 默认取渲染配置；开发构建里 URL 带 ?cam=near|mid|far 可临时换档（给镜头比选截图用）。 */
export function pickPreset(hash: string, devPages: boolean): CameraPreset {
  const fallback = config.cameraPreset as CameraPreset;
  if (!devPages) return fallback;
  const cam = new URLSearchParams(hash.split("?")[1] ?? "").get("cam");
  return isPreset(cam) ? cam : fallback;
}

function currentHash(): string {
  return typeof window === "undefined" ? "" : window.location.hash;
}

/** 本次页面使用的画框（模块加载时定一次）。 */
export const ACTIVE_FRAME: CameraFrame = cameraFrame(pickPreset(currentHash(), __SHJ_DEV_PAGES__));
