// 指向预览的 PixiJS 绘制（P1-C10）：把 aimGeometry 算出的世界坐标折线画到地面特效层。
// 颜色取 --world-* 调色板；填充加描边，不只靠颜色（描边形状本身就是预览）。
import { Graphics, type Container } from "pixi.js";
import { worldToScreen } from "../projection";
import type { AimGeometry } from "./aim-geometry";
import type { Palette } from "./palette";

const FILL_ALPHA = 0.28;
const LINE_WIDTH_PX = 2;

export interface AimPreviewLayer {
  /** 画出几何；null 清除。 */
  show(geometry: AimGeometry | null): void;
  destroy(): void;
}

export function createAimPreviewLayer(parent: Container, palette: Palette): AimPreviewLayer {
  const g = new Graphics();
  g.label = "aim-preview";
  parent.addChild(g);
  return {
    show(geometry) {
      g.clear();
      if (geometry === null || geometry.points.length < 2) return;
      const pts = geometry.points.map((p) => worldToScreen(p));
      g.moveTo(pts[0]?.sx ?? 0, pts[0]?.sy ?? 0);
      for (const p of pts.slice(1)) g.lineTo(p.sx, p.sy);
      if (geometry.closed) {
        g.closePath().fill({ color: palette.select, alpha: FILL_ALPHA });
        g.stroke({ width: LINE_WIDTH_PX, color: palette.select, alpha: 1 });
        return;
      }
      g.stroke({ width: LINE_WIDTH_PX, color: palette.select, alpha: 1 });
    },
    destroy() {
      g.destroy();
    },
  };
}
