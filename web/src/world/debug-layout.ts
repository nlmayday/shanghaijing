// 调试面板布局：放在摇杆区（画面左侧 zoneWidthRatio）右边、技能区左边之间的底部。
// 摇杆是浮动的，按下点可以在整个左侧区域，所以面板整块在这个区域之外。
// world.css 的 .world__debug 用同一组变量按同一公式定位；debug-layout.test.ts 在 844×390 与 1280×720 上验证不重叠。
import { HUD_LAYOUT } from "../app/panels/hud/hud-layout";
import protoConfig from "./data/proto-config.json";
import config from "./debug-config.json";

export interface Box {
  readonly left: number;
  readonly top: number;
  readonly right: number;
  readonly bottom: number;
}

const SAFE_MIN = 12;

/** 技能区（右下锚点的格子）占去的宽度，面板右缘留在它左边。 */
function rightReserve(): number {
  const extent = Math.max(...HUD_LAYOUT.filter((r) => r.anchor === "bottom-right").map((r) => r.x + r.w));
  return extent + config.gapU;
}

export function debugPanelBox(viewW: number, viewH: number): Box {
  const left = viewW * protoConfig.joystick.zoneWidthRatio + config.gapU;
  const width = Math.min(config.maxWidthU, viewW - left - rightReserve());
  const bottom = viewH - SAFE_MIN;
  return { left, top: bottom - config.maxHeightU, right: left + width, bottom };
}

/** 传给样式的无单位数；world.css 里乘 var(--u) 或百分比。 */
export function debugPanelVars(): Readonly<Record<`--${string}`, number>> {
  return {
    "--dbg-left-ratio": protoConfig.joystick.zoneWidthRatio,
    "--dbg-right-reserve": rightReserve(),
    "--dbg-max-width": config.maxWidthU,
    "--dbg-max-height": config.maxHeightU,
  };
}
