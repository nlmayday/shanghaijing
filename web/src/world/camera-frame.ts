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

export const isPreset = (v: string | null): v is CameraPreset => v !== null && Object.hasOwn(CAMERA_PRESETS, v);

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

/**
 * 当前使用的画框（P2-C11 世界接线：设置里的“镜头远近”运行中换档，不用重进游戏）。
 * 初值取渲染配置（开发构建可用 ?cam= 覆盖）；视口变换、镜头夹边、地面裁剪每次调用都读这里。
 */
let preset: CameraPreset = pickPreset(currentHash(), __SHJ_DEV_PAGES__);
let frame: CameraFrame = cameraFrame(preset);
const listeners = new Set<() => void>();

export function activeFrame(): CameraFrame {
  return frame;
}

export function activePreset(): CameraPreset {
  return preset;
}

/** 换档：不认识的档位或同一档不做任何事；换了就通知订阅者。 */
export function setCameraPreset(next: string): void {
  if (!isPreset(next) || next === preset) return;
  preset = next;
  frame = cameraFrame(next);
  listeners.forEach((l) => l());
}

export function subscribeFrame(listener: () => void): () => void {
  listeners.add(listener);
  return () => void listeners.delete(listener);
}

const MAX_ASPECT = config.maxAspect.width / config.maxAspect.height;

/**
 * 窗口里实际显示的逻辑画面范围（总指挥 2026-12-02：铺满窗口、不留黑边）。纵向取当前档位画框的高度，
 * 横向按窗口宽高比放宽；宽高比超过 21:9 时横向封顶在 21:9，纵向相应减少（上下裁边）。
 */
export function visibleFrame(windowW: number, windowH: number, base: CameraFrame = frame): CameraFrame {
  const aspect = windowH > 0 ? windowW / windowH : MAX_ASPECT;
  if (aspect <= MAX_ASPECT) return { width: base.height * aspect, height: base.height };
  const width = base.height * MAX_ASPECT;
  return { width, height: width / aspect };
}
