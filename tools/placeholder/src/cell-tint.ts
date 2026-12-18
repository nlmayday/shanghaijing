import { inflateSync } from "node:zlib";
import { encodePng } from "./png.ts";

/**
 * Per-cell colour adjustment of a grid atlas at pack time (data/assets/pipeline.yaml
 * `cell_tints`). A stop-gap until redrawn art arrives: the source PNG in art/ is never
 * touched, only the packed copy, so the runtime pays nothing. Each listed cell becomes
 * `out = in × gain + lift` per channel; a transition cell ("A>B": A on top, B below,
 * blended across 25%–75% of its height) can be adjusted only in its top or bottom half,
 * with the same linear ramp across the middle.
 */

export type CellPart = "all" | "top" | "bottom";
const PARTS: readonly CellPart[] = ["all", "top", "bottom"];

export interface TintCell {
  readonly col: number;
  readonly row: number;
  readonly part: CellPart;
}

export interface CellTint {
  readonly id: string;
  readonly cellPx: number;
  readonly gain: readonly [number, number, number];
  readonly lift: readonly [number, number, number];
  readonly reason: string;
  readonly cells: readonly TintCell[];
}

/** Where the transition blend starts and ends, as a fraction of the cell height. */
const RAMP_FROM = 0.25;
const RAMP_TO = 0.75;

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === "object" && v !== null && !Array.isArray(v);

function triple(v: unknown, what: string): readonly [number, number, number] {
  if (!Array.isArray(v) || v.length !== 3 || !v.every((n) => typeof n === "number" && Number.isFinite(n))) {
    throw new Error(`${what} 必须是三个数（R、G、B）`);
  }
  return [v[0], v[1], v[2]] as const;
}

function parseCell(v: unknown, where: string): TintCell {
  if (!Array.isArray(v) || v.length !== 3) throw new Error(`${where} 的 cells 每项写成 [列, 行, part]`);
  const [col, row, part] = v as unknown[];
  if (!Number.isInteger(col) || !Number.isInteger(row) || (col as number) < 0 || (row as number) < 0) {
    throw new Error(`${where} 的格子列、行必须是非负整数`);
  }
  if (!PARTS.includes(part as CellPart)) throw new Error(`${where} 的 part 只能是 ${PARTS.join("、")}`);
  return { col: col as number, row: row as number, part: part as CellPart };
}

/** `cell_tints:` of the pipeline file; absent means none. */
export function parseCellTints(raw: unknown, file: string): CellTint[] {
  if (raw === undefined) return [];
  if (!Array.isArray(raw)) throw new Error(`${file}: cell_tints 必须是列表`);
  return raw.map((item, i) => {
    const where = `${file}: cell_tints[${i}]`;
    if (!isRecord(item) || typeof item.id !== "string") throw new Error(`${where} 要有资源 id`);
    if (typeof item.reason !== "string" || item.reason.trim() === "") throw new Error(`${where} 要有写明原因的 reason`);
    if (!Number.isInteger(item.cell_px) || (item.cell_px as number) <= 0) throw new Error(`${where} 的 cell_px 必须是正整数`);
    if (!Array.isArray(item.cells) || item.cells.length === 0) throw new Error(`${where} 的 cells 不能为空`);
    return {
      id: item.id,
      cellPx: item.cell_px as number,
      gain: triple(item.gain, `${where} 的 gain`),
      lift: triple(item.lift, `${where} 的 lift`),
      reason: item.reason,
      cells: item.cells.map((c) => parseCell(c, where)),
    };
  });
}

export interface DecodedPng {
  readonly width: number;
  readonly height: number;
  readonly channels: 3 | 4;
  /** RGBA, alpha 255 for RGB sources. */
  readonly rgba: Uint8Array;
  pixel(x: number, y: number): number[];
}

function paeth(a: number, b: number, c: number): number {
  const p = a + b - c;
  const pa = Math.abs(p - a);
  const pb = Math.abs(p - b);
  const pc = Math.abs(p - c);
  return pa <= pb && pa <= pc ? a : pb <= pc ? b : c;
}

function unfilterRow(filter: number, line: Uint8Array, prev: Uint8Array, bpp: number): void {
  for (let x = 0; x < line.length; x++) {
    const a = x >= bpp ? line[x - bpp]! : 0;
    const b = prev[x]!;
    const c = x >= bpp ? prev[x - bpp]! : 0;
    const add = filter === 1 ? a : filter === 2 ? b : filter === 3 ? (a + b) >> 1 : filter === 4 ? paeth(a, b, c) : 0;
    line[x] = (line[x]! + add) & 0xff;
  }
}

/** Decodes an 8-bit, non-interlaced RGB or RGBA PNG; anything else is an error. */
export function decodePng(png: Buffer): DecodedPng {
  let off = 8;
  let header: Buffer | null = null;
  const idat: Buffer[] = [];
  while (off + 8 <= png.length) {
    const len = png.readUInt32BE(off);
    const type = png.toString("ascii", off + 4, off + 8);
    if (type === "IHDR") header = png.subarray(off + 8, off + 8 + len);
    if (type === "IDAT") idat.push(png.subarray(off + 8, off + 8 + len));
    off += 12 + len;
  }
  if (!header) throw new Error("PNG 没有 IHDR");
  const width = header.readUInt32BE(0);
  const height = header.readUInt32BE(4);
  const colourType = header[9];
  if (header[8] !== 8 || (colourType !== 2 && colourType !== 6) || header[12] !== 0) {
    throw new Error("按格调色只支持 8 位、不隔行的 RGB 或 RGBA PNG");
  }
  const channels = colourType === 6 ? 4 : 3;
  const stride = width * channels;
  const raw = inflateSync(Buffer.concat(idat));
  const rgba = new Uint8Array(width * height * 4);
  let prev = new Uint8Array(stride);
  for (let y = 0; y < height; y++) {
    const line = Uint8Array.from(raw.subarray(y * (stride + 1) + 1, (y + 1) * (stride + 1)));
    unfilterRow(raw[y * (stride + 1)]!, line, prev, channels);
    for (let x = 0; x < width; x++) {
      const to = (y * width + x) * 4;
      rgba.set(line.subarray(x * channels, x * channels + 3), to);
      rgba[to + 3] = channels === 4 ? line[x * 4 + 3]! : 255;
    }
    prev = line;
  }
  return {
    width,
    height,
    channels,
    rgba,
    pixel: (x, y) => Array.from(rgba.subarray((y * width + x) * 4, (y * width + x) * 4 + channels)),
  };
}

/** How much of the adjustment row `y` (0 = top of the cell) gets, 0 to 1. */
function rowWeight(part: CellPart, y: number, cellPx: number): number {
  if (part === "all") return 1;
  const f = (y + 0.5) / cellPx;
  const down = Math.min(1, Math.max(0, (f - RAMP_FROM) / (RAMP_TO - RAMP_FROM)));
  return part === "bottom" ? down : 1 - down;
}

function tintCell(img: DecodedPng, out: Uint8Array, tint: CellTint, cell: TintCell): void {
  const x0 = cell.col * tint.cellPx;
  const y0 = cell.row * tint.cellPx;
  if (x0 + tint.cellPx > img.width || y0 + tint.cellPx > img.height) {
    throw new Error(`${tint.id} 的格子 [${cell.col}, ${cell.row}] 超出图外（图 ${img.width}×${img.height}，格 ${tint.cellPx}）`);
  }
  for (let dy = 0; dy < tint.cellPx; dy++) {
    const w = rowWeight(cell.part, dy, tint.cellPx);
    if (w === 0) continue;
    for (let dx = 0; dx < tint.cellPx; dx++) {
      const at = ((y0 + dy) * img.width + x0 + dx) * 4;
      for (let k = 0; k < 3; k++) {
        const v = img.rgba[at + k]!;
        const target = v * tint.gain[k]! + tint.lift[k]!;
        out[at + k] = Math.min(255, Math.max(0, Math.round(v + w * (target - v))));
      }
    }
  }
}

/** The PNG with the tint's cells adjusted; same size and colour type as the source. */
export function applyCellTint(png: Buffer, tint: CellTint): Buffer {
  const img = decodePng(png);
  const out = Uint8Array.from(img.rgba);
  for (const cell of tint.cells) tintCell(img, out, tint, cell);
  return encodePng(img.width, img.height, out, img.channels);
}
