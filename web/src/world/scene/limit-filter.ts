// 大屏规则（用户 2026-12-02，world-projection.md“画面比例基准（mir3 对照）”）：比 1920×1080 大的窗口，
// 上限框（camera-frame.ts 的 limitBoxPx）以外画遮罩，遮罩区不给信息优势——其他玩家、怪物、掉落、名字条、
// 伤害数字、预警与技能表现一律不画。这里是两件纯计算：实体是否在框内（逻辑像素），遮罩的渐暗环（窗口像素）。
import { limitBoxPx, worldScale } from "../camera-frame";
import renderConfig from "../render-config.json";

export interface ScreenPt {
  readonly sx: number;
  readonly sy: number;
}

/** 判断一个逻辑像素点（与 worldToScreen 同口径）是否在上限框里。 */
export type LimitFilter = (p: ScreenPt) => boolean;

/** 镜头中心（逻辑像素）与窗口大小定下的上限框；框与窗口一样大时一律放行。 */
export function limitFilter(camera: ScreenPt, windowW: number, windowH: number, zoom = 1): LimitFilter {
  const box = limitBoxPx(windowW, windowH);
  const scale = worldScale(windowW, windowH) * zoom;
  const halfW = box.width / 2 / scale;
  const halfH = box.height / 2 / scale;
  return (p) => Math.abs(p.sx - camera.sx) <= halfW && Math.abs(p.sy - camera.sy) <= halfH;
}

export interface PxRect {
  readonly x: number;
  readonly y: number;
  readonly w: number;
  readonly h: number;
}

/** 遮罩的一圈：outer 减 inner 的环，透明度 alpha。 */
export interface VeilRing {
  readonly outer: PxRect;
  readonly inner: PxRect;
  readonly alpha: number;
}

const cfg = renderConfig.veil;

const inflate = (r: PxRect, d: number, w: number, h: number): PxRect => {
  const x = Math.max(0, r.x - d);
  const y = Math.max(0, r.y - d);
  return { x, y, w: Math.min(w, r.x + r.w + d) - x, h: Math.min(h, r.y + r.h + d) - y };
};

/** 上限框外的渐暗环（窗口像素，由内向外）；没有遮罩时为空。最后一环铺到窗口边、透明度到 maxAlpha。 */
export function veilRings(windowW: number, windowH: number): readonly VeilRing[] {
  const box = limitBoxPx(windowW, windowH);
  if (box.width >= windowW && box.height >= windowH) return [];
  const inner: PxRect = { x: (windowW - box.width) / 2, y: (windowH - box.height) / 2, w: box.width, h: box.height };
  const step = cfg.featherPx / cfg.steps;
  const rings: VeilRing[] = [];
  for (let i = 0; i < cfg.steps; i += 1) {
    rings.push({ outer: inflate(inner, (i + 1) * step, windowW, windowH), inner: inflate(inner, i * step, windowW, windowH), alpha: (cfg.maxAlpha * (i + 1)) / cfg.steps });
  }
  rings.push({ outer: { x: 0, y: 0, w: windowW, h: windowH }, inner: inflate(inner, cfg.featherPx, windowW, windowH), alpha: cfg.maxAlpha });
  return rings;
}

/**
 * 镜头跟随：始终以本人为中心，不按地图边夹住（总指挥 2026-12-02，用户截图里本人在地图角上时被挤到画面右下角）。
 * 地图外的区域画底色，和传统 PC 刷怪 MMO 一样；遮罩与实体过滤都以镜头为中心，所以也以本人为中心。
 */
export function followCamera(target: { readonly x: number; readonly y: number }): { x: number; y: number } {
  return { x: target.x, y: target.y };
}
