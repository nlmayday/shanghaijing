// 调试面板布局（PC，开发构建专用）：DEC-2026-167 后左下是聊天框、底部是技能底座，面板改放顶部：
// 目标切换按钮右边、断线横幅上方、小地图按钮列左边；与 HUD 同在 1280×720 设计单位里
// （world.css 的 .world__debug 带 data-viewport="hud-pc"，用同一组变量按同一公式定位），内容超出时面板内滚动。
import { HUD_LAYOUT, placeRects, type PlacedRect } from "../app/panels/hud/hud-layout";
import config from "./debug-config.json";

export interface Box {
  readonly left: number;
  readonly top: number;
  readonly right: number;
  readonly bottom: number;
}

const SAFE_MIN = 12;
/** 设计视口（左上与顶部居中锚定的格子按 1280×720 量）。 */
const DESIGN = { w: 1280, h: 720 } as const;

const placed = (id: string): PlacedRect | undefined => placeRects(HUD_LAYOUT, DESIGN.w, DESIGN.h).find((r) => r.id === id);

/** 面板左缘：目标框右边加间隙（切换目标按钮已并进小地图左侧那一列）。 */
function leftEdge(): number {
  return (placed("target")?.right ?? SAFE_MIN) + config.gapU;
}

/** 面板最大高度：到断线横幅上沿为止。 */
function maxHeight(): number {
  return Math.min(config.maxHeightU, (placed("net-banner")?.top ?? DESIGN.h) - config.gapU - SAFE_MIN);
}

/** 小地图左侧按钮列离右边的距离（右侧锚定的格子随视口宽度右移，按离右边的距离算）。 */
function rightReserve(): number {
  const col = HUD_LAYOUT.find((r) => r.id === "map-zoom-in");
  return col === undefined ? SAFE_MIN : col.x + col.w + config.gapU;
}

export function debugPanelBox(viewW: number, viewH: number): Box {
  const left = leftEdge();
  const width = Math.min(config.maxWidthU, viewW - rightReserve() - left);
  return { left, top: SAFE_MIN, right: left + width, bottom: Math.min(viewH, SAFE_MIN + maxHeight()) };
}

/** 传给样式的无单位数；world.css 里乘 var(--u)。 */
export function debugPanelVars(): Readonly<Record<`--${string}`, number>> {
  return {
    "--dbg-left": leftEdge(),
    "--dbg-max-width": config.maxWidthU,
    "--dbg-max-height": maxHeight(),
  };
}
