// 教学世界标记的投影换算（P2-B15）：世界层给窗口像素，引导层（TutorialMarks）要“相对屏幕中心、以 --u 为单位”的偏移。
export interface Size {
  readonly width: number;
  readonly height: number;
}

/** --u 的计算值（如 "1.333px"）换成像素数；读不到或不是正数时按 1。 */
export function unitPxOf(value: string): number {
  const n = Number.parseFloat(value);
  return Number.isFinite(n) && n > 0 ? n : 1;
}

export function markerOffset(client: { readonly x: number; readonly y: number }, viewport: Size, unitPx: number): { readonly x: number; readonly y: number } {
  return { x: (client.x - viewport.width / 2) / unitPx, y: (client.y - viewport.height / 2) / unitPx };
}

/**
 * 引导层（TutorialOverlay，data-viewport="hud-pc"）的 --u：固定 1px，不随窗口缩放（tokens.css）。
 * 不能用根元素的 --u（1920 宽时 1.333px），否则偏移整体缩小，屏幕外的箭头停在屏幕中间（2026-12-26 走查）。
 */
export const TUTORIAL_LAYER_UNIT_PX = 1;

export interface EdgePointer {
  readonly x: number;
  readonly y: number;
  /** 指向目标的角度：0 朝右，顺时针为正（屏幕 y 向下）。 */
  readonly angleDeg: number;
}

/**
 * 标记在屏幕外时的边缘指示：从屏幕中心朝目标的方向，停在离边缘 margin 的矩形上；在屏幕内（含边距）返回 null。
 * 偏移、半屏尺寸、边距同一单位（引导层的 --u）。
 */
export function edgePointer(offset: { readonly x: number; readonly y: number }, half: { readonly x: number; readonly y: number }, margin: number): EdgePointer | null {
  const hx = half.x - margin;
  const hy = half.y - margin;
  if (Math.abs(offset.x) <= hx && Math.abs(offset.y) <= hy) return null;
  const scale = Math.min(offset.x === 0 ? Infinity : hx / Math.abs(offset.x), offset.y === 0 ? Infinity : hy / Math.abs(offset.y));
  const angleDeg = Math.round((Math.atan2(offset.y, offset.x) * 180) / Math.PI);
  return { x: Math.round(offset.x * scale), y: Math.round(offset.y * scale), angleDeg };
}

/** 边缘箭头离屏幕边的距离（设计单位，界面参数）：避开四周的 HUD 面板与底部技能栏。 */
export const EDGE_MARGIN_U = 120;

/** 窗口像素 → 引导层偏移；在屏幕外时一并给出边缘箭头。 */
export function projectMarker(client: { readonly x: number; readonly y: number }, viewport: Size, unitPx: number): { readonly x: number; readonly y: number; readonly edge: EdgePointer | null } {
  const offset = markerOffset(client, viewport, unitPx);
  const half = { x: viewport.width / 2 / unitPx, y: viewport.height / 2 / unitPx };
  return { ...offset, edge: edgePointer(offset, half, EDGE_MARGIN_U) };
}
