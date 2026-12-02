// 固定像素镜头（2026-12-02 用户定画面比例照 mir3 原型，world-projection.md“画面比例基准（mir3 对照）”）：
// 世界缩放固定（1.75 米角色约 66 像素），任何窗口都不放大；比 1920×1080 小的窗口看得少。
// 大屏规则（用户 2026-12-02）：视野以参照窗口 1920×1080 的范围为上限框（横向约 44 米），框宽不超过框高的 21/9；
// 框外画遮罩、不画实体（scene/limit-filter.ts）。框四角离镜头中心不超过服务端可见范围进入半径减余量（测试核对）。
// 只改画面，不动投影常量与服务端可见范围。
import config from "./render-config.json";
import { screenToWorld } from "./projection";

export const CAMERA_PRESETS = config.cameraPresets;
export type CameraPreset = keyof typeof CAMERA_PRESETS;

/** 可见画面的大小（逻辑像素，即投影常量下的像素，未乘窗口缩放）。 */
export interface CameraFrame {
  readonly width: number;
  readonly height: number;
}

const MAX_ASPECT = config.maxAspect.width / config.maxAspect.height;
const REF = config.camera.referenceWindow;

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

/** 当前档位（P2-C11：设置里的“镜头远近”运行中换档，不用重进游戏）。初值取渲染配置（开发构建可用 ?cam= 覆盖）。 */
let preset: CameraPreset = pickPreset(currentHash(), __SHJ_DEV_PAGES__);
const listeners = new Set<() => void>();

export function activePreset(): CameraPreset {
  return preset;
}

/** 换档：不认识的档位或同一档不做任何事；换了就通知订阅者。 */
export function setCameraPreset(next: string): void {
  if (!isPreset(next) || next === preset) return;
  preset = next;
  listeners.forEach((l) => l());
}

export function subscribeFrame(listener: () => void): () => void {
  listeners.add(listener);
  return () => void listeners.delete(listener);
}

/** 逻辑像素半宽、半高的视野矩形，四角离中心的地面距离（米）。投影是线性的，四角等距。 */
function cornerMetres(halfW: number, halfH: number): number {
  const c = screenToWorld(halfW, halfH, 0);
  return Math.hypot(c.x, c.y);
}

/** 窗口像素 ÷ 逻辑像素：固定像素基准 × 档位系数，不随窗口大小变。 */
export function worldScale(_windowW: number, _windowH: number, p: CameraPreset = preset): number {
  return config.camera.pixelScale * CAMERA_PRESETS[p].zoom;
}

/** 窗口里实际显示的逻辑画面范围：窗口像素 ÷ 缩放，铺满窗口、不留黑边（地面按它裁剪）。 */
export function visibleFrame(windowW: number, windowH: number, p: CameraPreset = preset): CameraFrame {
  const s = worldScale(windowW, windowH, p);
  return { width: windowW / s, height: windowH / s };
}

/**
 * 上限框（窗口像素，居中）：标准档在参照窗口里看到的世界范围，换到当前档位的缩放下；不超过窗口，框宽不超过框高的 21/9。
 * 框外的地面盖遮罩、实体不画。
 */
export function limitBoxPx(windowW: number, windowH: number, p: CameraPreset = preset): CameraFrame {
  const k = CAMERA_PRESETS[p].zoom;
  const height = Math.min(windowH, REF.height * k);
  const width = Math.min(windowW, REF.width * k, height * MAX_ASPECT);
  return { width, height };
}

/** 上限框的逻辑像素大小：镜头按它夹在地图内（大屏时角色在地图边上也不会落到遮罩里）。 */
export function limitFrame(windowW: number, windowH: number, p: CameraPreset = preset): CameraFrame {
  const box = limitBoxPx(windowW, windowH, p);
  const s = worldScale(windowW, windowH, p);
  return { width: box.width / s, height: box.height / s };
}

/** 窗口比上限框大（有一圈遮罩）。 */
export function veilActive(windowW: number, windowH: number, p: CameraPreset = preset): boolean {
  const box = limitBoxPx(windowW, windowH, p);
  return box.width < windowW || box.height < windowH;
}

/** 上限框四角离镜头中心的地面距离（米），给测试与文档核对可见范围保护用。 */
export function cornerDistanceM(windowW: number, windowH: number, p: CameraPreset = preset): number {
  const box = limitBoxPx(windowW, windowH, p);
  const s = worldScale(windowW, windowH, p);
  return cornerMetres(box.width / 2 / s, box.height / 2 / s);
}

/** 参照窗口（默认 1920×1080）下当前档位的可见画面：没有窗口尺寸时的默认值（镜头夹边、地面裁剪）。 */
export function activeFrame(): CameraFrame {
  return visibleFrame(REF.width, REF.height);
}

/** 参照窗口下某一档横向能看到的米数（设置里“约多少米”）。 */
export function presetMetersAcross(p: CameraPreset): number {
  return visibleFrame(REF.width, REF.height, p).width / (config.tileHalfWidthPx * Math.SQRT2);
}
