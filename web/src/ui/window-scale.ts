// 窗口整体缩放（巡检 2026-12-29，总指挥裁定 2）：视口宽 windowScaleFullWidthPx 及以上为 1，往下按宽度线性缩，最小 windowScaleMin。
// Window 用 CSS zoom 整体缩放（格子、字号、内边距一起）；默认落点（app/panels/window-layout）按缩放后的屏幕大小算。
import config from "./ui-config.json";

export function windowScale(view: { readonly width: number; readonly height?: number }): number {
  const s = view.width / config.windowScaleFullWidthPx;
  return Math.round(Math.min(1, Math.max(config.windowScaleMin, s)) * 1000) / 1000;
}
