// 原型里的简单标记：自己的角色（P0-C11 换成 Flare 占位精灵）与点地目标。
import { Container, Graphics } from "pixi.js";
import { worldCircleRadiiPx, worldToScreen } from "../projection";
import type { Palette } from "./palette";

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

export function drawTargetMarker(palette: Palette): Graphics {
  const { rx, ry } = worldCircleRadiiPx(0.5);
  const g = new Graphics();
  g.ellipse(0, 0, rx, ry).stroke({ width: 2, color: palette.outline, alpha: 0.9 });
  g.visible = false;
  return g;
}
