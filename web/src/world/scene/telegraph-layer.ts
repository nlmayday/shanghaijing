// 地面预警的 PixiJS 绘制（P1-C11）：世界坐标折线 → 投影后的多边形，轮廓加填充；敌方再叠斜纹。
// 不出图（world-projection.md §4）。颜色取调色板：敌方用 boss（风险色），自己用 select。
// 接口只接收“几何 + 敌我 + 进度”，以后 P1-C15 的表现注册表可以在外面包一层，按 cue_id 换样式。
import { Graphics, type Container } from "pixi.js";
import { worldToScreen } from "../projection";
import config from "../render-config.json";
import countdownConfig from "./telegraph-countdown-config.json";
import edgeConfig from "./telegraph-edge-config.json";
import { edgeStrokes, type ScreenPt, type ZoneEdge } from "./telegraph-edge";
import type { AimGeometry } from "./aim-geometry";
import { hatchSegments } from "./hatch";
import type { Palette } from "./palette";
import { telegraphStyle, type RenderQuality } from "./telegraph-style";

export interface TelegraphDraw {
  readonly geometry: AimGeometry;
  readonly hostile: boolean;
  /** 前摇进度 0 到 1。 */
  readonly progress: number;
  /** 倒计时（P2-C15）：同一形状按进度长到满的那一块；没有为 null 或不给。 */
  readonly countdown?: AimGeometry | null;
  /** 区域边缘（P2-C15，按 cue_id）；不给是实线。 */
  readonly edge?: ZoneEdge;
}

function strokeOutline(g: Graphics, pts: readonly ScreenPt[], closed: boolean, edge: ZoneEdge, width: number, color: number, k: number): void {
  const strokes = closed ? edgeStrokes(pts, edge) : { paths: [{ points: pts, closed: false }], dots: [] };
  for (const path of strokes.paths) {
    g.moveTo(path.points[0]?.sx ?? 0, path.points[0]?.sy ?? 0);
    for (const p of path.points.slice(1)) g.lineTo(p.sx, p.sy);
    if (path.closed) g.closePath();
  }
  if (strokes.paths.length > 0) g.stroke({ width, color, alpha: 1 });
  for (const d of strokes.dots) g.circle(d.sx, d.sy, edgeConfig.dotRadiusPx * k).fill({ color, alpha: 1 });
}

function fillCountdown(g: Graphics, geometry: AimGeometry | null | undefined, color: number): void {
  if (geometry === null || geometry === undefined || !geometry.closed || geometry.points.length < 3) return;
  const pts = geometry.points.map((p) => worldToScreen(p));
  g.moveTo(pts[0]?.sx ?? 0, pts[0]?.sy ?? 0);
  for (const p of pts.slice(1)) g.lineTo(p.sx, p.sy);
  g.closePath().fill({ color, alpha: countdownConfig.fillAlpha });
}

export interface TelegraphLayer {
  /** 每帧调用：清掉上一帧，画出当前全部预警。 */
  show(draws: readonly TelegraphDraw[]): void;
  setQuality(quality: RenderQuality): void;
  /** 线宽、斜纹间距的系数（滚轮拉近时按 1 / 拉近系数，屏幕上的线不跟着变粗）；默认 1。 */
  setStrokeScale(k: number): void;
  destroy(): void;
}

export function createTelegraphLayer(parent: Container, palette: Palette, initial: RenderQuality = "high"): TelegraphLayer {
  const g = new Graphics();
  g.label = "telegraph";
  parent.addChild(g);
  let quality = initial;
  let k = 1;
  return {
    show(draws) {
      g.clear();
      for (const d of draws) {
        const style = telegraphStyle(quality, d.hostile, d.progress);
        if (!style.visible || d.geometry.points.length < 2) continue;
        const color = d.hostile ? palette.boss : palette.select;
        const pts = d.geometry.points.map((p) => worldToScreen(p));
        g.moveTo(pts[0]?.sx ?? 0, pts[0]?.sy ?? 0);
        for (const p of pts.slice(1)) g.lineTo(p.sx, p.sy);
        if (d.geometry.closed) g.closePath().fill({ color, alpha: style.fillAlpha });
        fillCountdown(g, d.countdown, color);
        if (style.hatch && d.geometry.closed) {
          for (const s of hatchSegments(pts, config.telegraph.hatchSpacingPx * k)) g.moveTo(s.a.sx, s.a.sy).lineTo(s.b.sx, s.b.sy);
          g.stroke({ width: config.telegraph.hatchWidthPx * k, color, alpha: config.telegraph.hatchAlpha });
        }
        strokeOutline(g, pts, d.geometry.closed, d.edge ?? "solid", style.lineWidthPx * k, color, k);
      }
    },
    setQuality(next) {
      quality = next;
    },
    setStrokeScale(next) {
      k = next;
    },
    destroy() {
      g.destroy();
    },
  };
}
