// P2-C12：持续地面区域的 PixiJS 绘制。放在技能预警下面（同一层里先加），整体比预警淡；敌方叠斜纹，不只靠颜色。
// 绘制数据由 ground-area-draws.ts 给出（纯函数，有单测），这里只负责画。
import { Graphics, type Container } from "pixi.js";
import { worldToScreen } from "../projection";
import config from "../render-config.json";
import type { GroundAreaDraw } from "./ground-area-draws";
import { hatchSegments } from "./hatch";

export interface GroundAreaLayer {
  /** 每帧调用：清掉上一帧，画出当前全部区域。 */
  show(draws: readonly GroundAreaDraw[]): void;
  destroy(): void;
}

export function createGroundAreaLayer(parent: Container): GroundAreaLayer {
  const g = new Graphics();
  g.label = "ground-areas";
  parent.addChildAt(g, 0);
  return {
    show(draws) {
      g.clear();
      for (const d of draws) {
        const pts = d.geometry.points.map((p) => worldToScreen(p));
        const { color, fillAlpha, strokeAlpha, strokePx, hatched, hatchAlpha } = d.style;
        g.moveTo(pts[0]?.sx ?? 0, pts[0]?.sy ?? 0);
        for (const p of pts.slice(1)) g.lineTo(p.sx, p.sy);
        g.closePath().fill({ color, alpha: fillAlpha });
        if (hatched) {
          for (const s of hatchSegments(pts, config.telegraph.hatchSpacingPx)) g.moveTo(s.a.sx, s.a.sy).lineTo(s.b.sx, s.b.sy);
          g.stroke({ width: config.telegraph.hatchWidthPx, color, alpha: hatchAlpha });
        }
        g.moveTo(pts[0]?.sx ?? 0, pts[0]?.sy ?? 0);
        for (const p of pts.slice(1)) g.lineTo(p.sx, p.sy);
        g.closePath().stroke({ width: strokePx, color, alpha: strokeAlpha });
      }
    },
    destroy() {
      g.destroy();
    },
  };
}
