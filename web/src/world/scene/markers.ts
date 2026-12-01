// 原型里的简单标记：自己的角色（P0-C11 换成 Flare 占位精灵）与点地目标。
import { Container, Graphics } from "pixi.js";
import { worldCircleRadiiPx, worldToScreen } from "../projection";
import config from "../render-config.json";
import type { Palette } from "./palette";

/** tint 的中性底色（乘任何 tint 都等于 tint 本身），不是显示颜色。 */
const WHITE = 0xffffff;

/** 角色体高（米），只用于画占位立柱。 */
const BODY_HEIGHT_M = 1.75;
const BODY_RADIUS_M = 0.3;

export function drawPlayerMarker(palette: Palette): Container {
  const node = new Container({ label: "self" });
  const shadow = worldCircleRadiiPx(BODY_RADIUS_M);
  const top = worldToScreen({ x: 0, y: 0, z: BODY_HEIGHT_M });
  const g = new Graphics();
  g.ellipse(0, 0, shadow.rx, shadow.ry).fill({ color: palette.bg, alpha: 0.5 });
  g.roundRect(-shadow.rx * 0.7, top.sy, shadow.rx * 1.4, -top.sy, shadow.rx * 0.7).fill({ color: palette.player });
  g.stroke({ width: 1, color: palette.outline, alpha: 0.6 });
  node.addChild(g);
  return node;
}

/** 选中标记（P1 v0.1）：粗圈加填充，比悬停圈强；颜色取 --world-select。 */
export function drawSelectMark(palette: Palette): Graphics {
  const m = config.marks;
  const { rx, ry } = worldCircleRadiiPx(m.selectRadiusM);
  const g = new Graphics({ label: "select-mark" });
  g.ellipse(0, 0, rx, ry).fill({ color: palette.select, alpha: m.selectFillAlpha });
  g.ellipse(0, 0, rx, ry).stroke({ width: m.selectLinePx, color: palette.select });
  g.visible = false;
  return g;
}

/** 悬停标记（P1 v0.1）：细圈淡填充，画成白色，按关系用 tint 上色。 */
export function drawHoverMark(): Graphics {
  const m = config.marks;
  const { rx, ry } = worldCircleRadiiPx(m.hoverRadiusM);
  const g = new Graphics({ label: "hover-mark" });
  g.ellipse(0, 0, rx, ry).fill({ color: WHITE, alpha: m.hoverFillAlpha });
  g.ellipse(0, 0, rx, ry).stroke({ width: m.hoverLinePx, color: WHITE, alpha: m.hoverAlpha });
  g.visible = false;
  return g;
}

export function drawTargetMarker(palette: Palette): Graphics {
  const { rx, ry } = worldCircleRadiiPx(0.5);
  const g = new Graphics();
  g.ellipse(0, 0, rx, ry).stroke({ width: 2, color: palette.outline, alpha: 0.9 });
  g.visible = false;
  return g;
}
