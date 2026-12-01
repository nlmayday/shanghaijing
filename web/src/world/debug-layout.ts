// 调试面板布局（PC，P1-C18）：贴左下角，右缘停在底部技能栏左边；与 HUD 同在 1280×720 设计单位里
// （world.css 的 .world__debug 带 data-viewport="hud-pc"，用同一组变量按同一公式定位）。手机摇杆区的避让随手机布局放到 P9。
import { HUD_LAYOUT } from "../app/panels/hud/hud-layout";
import config from "./debug-config.json";

export interface Box {
  readonly left: number;
  readonly top: number;
  readonly right: number;
  readonly bottom: number;
}

const SAFE_MIN = 12;

/** 底部居中技能栏的半宽（从屏幕中线到最左格左缘），加上与面板之间的间隙。 */
function barHalf(): number {
  const bar = HUD_LAYOUT.filter((r) => r.anchor === "bottom-center" && r.transient !== true);
  return Math.max(...bar.map((r) => r.w / 2 - r.x)) + config.gapU;
}

export function debugPanelBox(viewW: number, viewH: number): Box {
  const left = SAFE_MIN;
  const width = Math.min(config.maxWidthU, viewW / 2 - barHalf() - left);
  const bottom = viewH - SAFE_MIN;
  return { left, top: bottom - config.maxHeightU, right: left + width, bottom };
}

/** 传给样式的无单位数；world.css 里乘 var(--u) 或百分比。 */
export function debugPanelVars(): Readonly<Record<`--${string}`, number>> {
  return {
    "--dbg-bar-half": barHalf(),
    "--dbg-max-width": config.maxWidthU,
    "--dbg-max-height": config.maxHeightU,
  };
}
