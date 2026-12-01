// 程序化地面来源（P1 v0.1，地表图集到之前的占位）：输入是“某点的材质名”（与烘焙地表层一致：
// grass、dirt、stone、shallow_water），按材质画草地明暗斑块与小草碎石、泥路、石板与石缝、浅水与波纹。
// 颜色只取 --world-* tokens，取值按坐标哈希（ground-noise.ts），确定性。实现 ground.ts 的 GroundSource。
import { Graphics } from "pixi.js";
import { worldToScreen } from "../projection";
import config from "../render-config.json";
import type { GroundChunkRect, GroundSource } from "./ground";
import { groundCell, groundDecor, materialOf, type GroundDecor } from "./ground-noise";
import type { Palette } from "./palette";

const g = config.ground;
/** 色块向外多画一点，免得相邻色块之间露缝（米）。 */
const SEAM_M = 0.03;
const TUFT_BLADES = [-0.35, 0, 0.35] as const;
const TUFT_LINE_PX = 1;
const FLAT = 0.6;
const DECOR_MIN = 0.6;
const HALF = 0.5;

/** 某点（米）的材质名；不认识的名字按草地画。 */
export type MaterialAt = (x: number, y: number) => string;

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

function drawCells(gr: Graphics, r: GroundChunkRect, palette: Palette, materialAt: MaterialAt): void {
  const seams: number[][] = [];
  for (let ix = Math.floor(r.x0 / g.cellM); ix * g.cellM < r.x1; ix += 1) {
    for (let iy = Math.floor(r.y0 / g.cellM); iy * g.cellM < r.y1; iy += 1) {
      const x0 = ix * g.cellM;
      const y0 = iy * g.cellM;
      const c = groundCell(ix, iy, materialOf(materialAt(x0 + g.cellM * HALF, y0 + g.cellM * HALF)));
      const x1 = Math.min(r.x1, x0 + g.cellM);
      const y1 = Math.min(r.y1, y0 + g.cellM);
      gr.poly(diamond(x0, y0, Math.min(r.x1, x1 + SEAM_M), Math.min(r.y1, y1 + SEAM_M))).fill({ color: palette[c.colorKey] });
      if (c.seam) seams.push(diamond(x0, y0, x1, y1));
    }
  }
  for (const s of seams) gr.poly(s);
  if (seams.length > 0) gr.stroke({ width: g.seamLinePx, color: palette["stone-seam"] });
}

function drawOne(gr: Graphics, d: GroundDecor, at: { sx: number; sy: number }, palette: Palette): void {
  const size = DECOR_MIN + (1 - DECOR_MIN) * d.size;
  if (d.kind === "pebble") {
    const rad = g.pebbleRadiusPx * size;
    gr.ellipse(at.sx, at.sy, rad, rad * FLAT).fill({ color: palette.pebble });
  } else if (d.kind === "ripple") {
    const rad = g.rippleRadiusPx * size;
    gr.ellipse(at.sx, at.sy, rad, rad * FLAT * HALF).stroke({ width: TUFT_LINE_PX, color: palette.ripple });
  } else {
    const h = g.tuftHeightPx * size;
    for (const lean of TUFT_BLADES) gr.moveTo(at.sx, at.sy).lineTo(at.sx + lean * h, at.sy - h * (1 - Math.abs(lean) * HALF));
    gr.stroke({ width: TUFT_LINE_PX, color: palette.tuft });
  }
}

function drawDecor(gr: Graphics, r: GroundChunkRect, palette: Palette, materialAt: MaterialAt): void {
  for (let ix = Math.floor(r.x0); ix < r.x1; ix += 1) {
    for (let iy = Math.floor(r.y0); iy < r.y1; iy += 1) {
      const d = groundDecor(ix, iy, materialOf(materialAt(ix + HALF, iy + HALF)));
      if (d) drawOne(gr, d, worldToScreen({ x: ix + d.ox, y: iy + d.oy }), palette);
    }
  }
}

export function createProceduralGroundSource(palette: Palette, materialAt: MaterialAt): GroundSource {
  return {
    drawChunk(rect) {
      const gr = new Graphics({ label: `ground-${rect.cx}-${rect.cy}` });
      drawCells(gr, rect, palette, materialAt);
      drawDecor(gr, rect, palette, materialAt);
      return gr;
    },
  };
}
