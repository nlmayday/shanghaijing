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

/** 当前页面的 --u（根元素上的计算值）。 */
export function documentUnitPx(): number {
  return unitPxOf(getComputedStyle(document.documentElement).getPropertyValue("--u"));
}
