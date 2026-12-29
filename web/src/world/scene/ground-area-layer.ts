// P2-C12：持续地面区域的 PixiJS 绘制。放在技能预警下面（同一层里先加），整体比预警淡。
// 纹理与外沿按 ground-area-style（敌对伤害斜纹、减速点阵、治疗柔边），收缩环、淡出、脉冲、同根分摊由 ground-area-draws 算好，
// 这里只负责画。
import { Graphics, type Container } from "pixi.js";
import { worldToScreen } from "../projection";
import config from "../render-config.json";
import type { Pt } from "./aim-geometry";
import { dotPoints } from "./dots";
import type { GroundAreaDraw } from "./ground-area-draws";
import { hatchSegments, type ScreenPt } from "./hatch";

export interface GroundAreaLayer {
  /** 每帧调用：清掉上一帧，画出当前全部区域。 */
  show(draws: readonly GroundAreaDraw[]): void;
  /** 线宽、纹理间距的系数（滚轮拉近时按 1 / 拉近系数）；默认 1。 */
  setStrokeScale(k: number): void;
  destroy(): void;
}

const outline = (g: Graphics, pts: readonly ScreenPt[]): Graphics => {
  g.moveTo(pts[0]?.sx ?? 0, pts[0]?.sy ?? 0);
  for (const p of pts.slice(1)) g.lineTo(p.sx, p.sy);
  return g.closePath();
};

const toScreen = (points: readonly Pt[]): ScreenPt[] => points.map((p) => worldToScreen(p));

function drawPattern(g: Graphics, d: GroundAreaDraw, pts: readonly ScreenPt[], k: number): void {
  const { color, pattern, patternAlpha } = d.style;
  const alpha = patternAlpha * d.alpha;
  if (pattern === "hatch") {
    for (const s of hatchSegments(pts, config.telegraph.hatchSpacingPx * k)) g.moveTo(s.a.sx, s.a.sy).lineTo(s.b.sx, s.b.sy);
    g.stroke({ width: config.telegraph.hatchWidthPx * k, color, alpha });
  } else if (pattern === "dots") {
    const a = config.groundAreas;
    for (const p of dotPoints(pts, a.dotSpacingPx * k)) g.circle(p.sx, p.sy, a.dotRadiusPx * k);
    g.fill({ color, alpha });
  }
}

function drawEdge(g: Graphics, d: GroundAreaDraw, pts: readonly ScreenPt[], k: number): void {
  const { color, strokeAlpha, strokePx, edge } = d.style;
  const a = config.groundAreas;
  if (edge === "soft") {
    outline(g, pts).stroke({ width: strokePx * a.softEdgeWidthMul * k, color, alpha: a.softEdgeAlpha * d.alpha });
    outline(g, pts).stroke({ width: strokePx * k, color, alpha: (strokeAlpha / 2) * d.alpha });
  } else {
    outline(g, pts).stroke({ width: strokePx * k, color, alpha: strokeAlpha * d.alpha });
  }
}

export function createGroundAreaLayer(parent: Container): GroundAreaLayer {
  const g = new Graphics();
  g.label = "ground-areas";
  parent.addChildAt(g, 0);
  let k = 1;
  return {
    show(draws) {
      g.clear();
      for (const d of draws) {
        const pts = toScreen(d.geometry.points);
        outline(g, pts).fill({ color: d.style.color, alpha: d.fillAlpha * d.alpha });
        drawPattern(g, d, pts, k);
        drawEdge(g, d, pts, k);
        if (d.ring) outline(g, toScreen(d.ring.points)).stroke({ width: d.style.strokePx * k, color: d.style.color, alpha: config.groundAreas.ringAlpha * d.alpha });
      }
    },
    setStrokeScale(next) {
      k = next;
    },
    destroy() {
      g.destroy();
    },
  };
}
