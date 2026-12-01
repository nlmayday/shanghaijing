// 程序化地面来源（P1 v0.1，地表图集到之前的占位）：草地明暗斑块、泥地色带、零星小草与碎石，
// 颜色只取 --world-* tokens，取值按坐标哈希（ground-noise.ts），确定性。实现 ground.ts 的 GroundSource。
import { Graphics } from "pixi.js";
import { worldToScreen } from "../projection";
import config from "../render-config.json";
import type { GroundChunkRect, GroundSource } from "./ground";
import { groundCell, groundDecor } from "./ground-noise";
import type { Palette } from "./palette";

const g = config.ground;
/** 色块向外多画一点，免得相邻色块之间露缝（米）。 */
const SEAM_M = 0.03;
const TUFT_BLADES = [-0.35, 0, 0.35] as const;
const TUFT_LINE_PX = 1;
const PEBBLE_FLAT = 0.6;
const DECOR_MIN = 0.6;
const HALF = 0.5;

const diamond = (x0: number, y0: number, x1: number, y1: number): number[] => {
  const corners: readonly (readonly [number, number])[] = [
    [x0, y0],
    [x1, y0],
    [x1, y1],
    [x0, y1],
  ];
  return corners.flatMap(([x, y]) => {
    const s = worldToScreen({ x, y });
    return [s.sx, s.sy];
  });
};

function drawCells(gr: Graphics, r: GroundChunkRect, palette: Palette): void {
  const tones = [palette["ground-dark"], palette.ground, palette["ground-light"], palette["ground-lighter"]];
  for (let ix = Math.floor(r.x0 / g.cellM); ix * g.cellM < r.x1; ix += 1) {
    for (let iy = Math.floor(r.y0 / g.cellM); iy * g.cellM < r.y1; iy += 1) {
      const x0 = ix * g.cellM;
      const y0 = iy * g.cellM;
      const c = groundCell(ix, iy);
      const color = c.dirt ? palette.dirt : (tones[c.tone] ?? palette.ground);
      gr.poly(diamond(x0, y0, Math.min(r.x1, x0 + g.cellM + SEAM_M), Math.min(r.y1, y0 + g.cellM + SEAM_M))).fill({ color });
    }
  }
}

function drawDecor(gr: Graphics, r: GroundChunkRect, palette: Palette): void {
  for (let ix = Math.floor(r.x0); ix < r.x1; ix += 1) {
    for (let iy = Math.floor(r.y0); iy < r.y1; iy += 1) {
      const d = groundDecor(ix, iy);
      if (!d) continue;
      const p = worldToScreen({ x: ix + d.ox, y: iy + d.oy });
      const size = DECOR_MIN + (1 - DECOR_MIN) * d.size;
      if (d.kind === "pebble") {
        const rad = g.pebbleRadiusPx * size;
        gr.ellipse(p.sx, p.sy, rad, rad * PEBBLE_FLAT).fill({ color: palette.pebble });
        continue;
      }
      const h = g.tuftHeightPx * size;
      for (const lean of TUFT_BLADES) gr.moveTo(p.sx, p.sy).lineTo(p.sx + lean * h, p.sy - h * (1 - Math.abs(lean) * HALF));
    }
  }
  gr.stroke({ width: TUFT_LINE_PX, color: palette.tuft });
}

export function createProceduralGroundSource(palette: Palette): GroundSource {
  return {
    drawChunk(rect) {
      const gr = new Graphics({ label: `ground-${rect.cx}-${rect.cy}` });
      drawCells(gr, rect, palette);
      drawDecor(gr, rect, palette);
      return gr;
    },
  };
}
