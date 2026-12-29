import { basename } from "node:path";
import { pruneStale, writeHashed } from "./hashname.ts";
import { type Profile, pngSize, toWebp } from "./webp.ts";

/**
 * Sequence-frame atlases and their frame tables (docs/architecture/assets.md §4):
 * art/sprites/<ID>.png + <ID>.json. One row per direction in the order of
 * ATLAS_DIRECTIONS, one column per frame, actions as runs of columns.
 */

export const ATLAS_DIRECTIONS = ["S", "SW", "W", "NW", "N", "NE", "E", "SE"] as const;
export const ATLAS_TYPE = "atlas";
/** The one action every atlas must have; the client falls back to it for missing ones. */
export const REQUIRED_ACTION = "idle";
/** Largest texture edge many GPUs accept; a bigger atlas fails to upload on them. */
export const MAX_TEXTURE_EDGE = 8192;

interface Size {
  readonly width: number;
  readonly height: number;
}

/** What a skin must keep identical to the resource it replaces (§6). */
export interface AtlasSpec {
  readonly cell: readonly [number, number];
  readonly anchor: readonly [number, number];
  readonly directions: readonly string[];
  readonly actions: readonly string[];
}

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === "object" && v !== null && !Array.isArray(v);
const isInt = (v: unknown, min: number): v is number => typeof v === "number" && Number.isInteger(v) && v >= min;
const isPair = (v: unknown, min: number): v is [number, number] => Array.isArray(v) && v.length === 2 && v.every((n) => isInt(n, min));

/** Every problem with a frame table, each prefixed with the resource ID; empty means valid. */
/** `packScale`：打包时的缩放（怪物图集缩到显示尺寸时是帧表的 scale），纹理上限按缩后的尺寸查。 */
export function validateFrameTable(raw: unknown, id: string, size: Size, packScale = 1): string[] {
  const where = `帧表 ${id}`;
  if (!isRecord(raw)) return [`${where}：不是 JSON 对象`];
  const errors: string[] = [];
  if (raw.id !== undefined && raw.id !== id) errors.push(`${where}：id 字段是 ${String(raw.id)}，与文件名不符`);
  if (raw.scale !== undefined && !(typeof raw.scale === "number" && raw.scale > 0)) errors.push(`${where}：scale 必须是正数`);
  const dirs = raw.directions;
  if (!Array.isArray(dirs) || dirs.length !== ATLAS_DIRECTIONS.length || dirs.some((d, i) => d !== ATLAS_DIRECTIONS[i])) {
    errors.push(`${where}：directions 必须恰为 ${ATLAS_DIRECTIONS.join(",")}`);
  }
  if (!isPair(raw.cell, 1)) {
    errors.push(`${where}：cell 必须是两个正整数 [宽, 高]`);
    return errors;
  }
  const [cw, ch] = raw.cell;
  if (!isPair(raw.anchor, 0) || raw.anchor[0] >= cw || raw.anchor[1] >= ch) errors.push(`${where}：anchor 必须是格内的整数坐标（0 ≤ x < ${cw}，0 ≤ y < ${ch}）`);
  errors.push(...gridErrors(where, size, cw, ch, packScale));
  errors.push(...actionErrors(where, raw.actions, Math.floor(size.width / cw)));
  return errors;
}

function gridErrors(where: string, size: Size, cw: number, ch: number, packScale: number): string[] {
  const errors: string[] = [];
  const packedW = Math.round(size.width * packScale);
  const packedH = Math.round(size.height * packScale);
  if (packedW > MAX_TEXTURE_EDGE || packedH > MAX_TEXTURE_EDGE) {
    errors.push(`${where}：图集打包后 ${packedW}×${packedH} 超过显卡纹理上限 ${MAX_TEXTURE_EDGE}（任一边不得大于它），减小格宽或拆分`);
  }
  if (size.width % cw !== 0) errors.push(`${where}：图集宽 ${size.width} 不是格宽 ${cw} 的整数倍`);
  if (size.height % ch !== 0) errors.push(`${where}：图集高 ${size.height} 不是格高 ${ch} 的整数倍`);
  else if (size.height / ch !== ATLAS_DIRECTIONS.length) errors.push(`${where}：图集有 ${size.height / ch} 行，应为 ${ATLAS_DIRECTIONS.length} 行（每个方向一行）`);
  return errors;
}

function actionErrors(where: string, actions: unknown, columns: number): string[] {
  if (!isRecord(actions) || Object.keys(actions).length === 0) return [`${where}：actions 必须是非空对象`];
  // 客户端（P2-C21）没有 idle 就整份拒绝；walk/run、attack、hit、death 可缺，播放时退回 idle。
  const errors: string[] = actions[REQUIRED_ACTION] === undefined ? [`${where}：缺 ${REQUIRED_ACTION} 动作（客户端必需）`] : [];
  for (const [name, a] of Object.entries(actions)) {
    const at = `${where} 动作 ${name}`;
    if (!isRecord(a) || !isInt(a.first, 0) || !isInt(a.frames, 1)) {
      errors.push(`${at}：first 必须是非负整数、frames 必须是正整数`);
      continue;
    }
    if (a.first + a.frames > columns) errors.push(`${at}：第 ${a.first}–${a.first + a.frames - 1} 列越出图集的 ${columns} 列`);
    if (!isInt(a.ms, 1)) errors.push(`${at}：ms 必须是正整数`);
    if (typeof a.loop !== "boolean") errors.push(`${at}：loop 必须是 true 或 false`);
    if (a.hit_frame !== undefined && !(isInt(a.hit_frame, 0) && a.hit_frame < a.frames)) errors.push(`${at}：hit_frame 必须在 0–${a.frames - 1} 之间`);
    if (a.stride_m !== undefined && !(typeof a.stride_m === "number" && a.stride_m > 0)) errors.push(`${at}：stride_m 必须是正数`);
  }
  return errors;
}

/** The comparable spec of a frame table that passed validateFrameTable. */
export function atlasSpec(table: Record<string, unknown>): AtlasSpec {
  return {
    cell: table.cell as [number, number],
    anchor: table.anchor as [number, number],
    directions: table.directions as string[],
    actions: Object.keys(table.actions as Record<string, unknown>).sort(),
  };
}

/** Why a skin atlas does not fit the base one; empty when it does. */
export function specMismatch(base: AtlasSpec, skin: AtlasSpec): string[] {
  const same = (a: readonly unknown[], b: readonly unknown[]): boolean => a.length === b.length && a.every((v, i) => v === b[i]);
  const out: string[] = [];
  if (!same(base.cell, skin.cell)) out.push(`cell ${skin.cell.join("×")} ≠ 基础 ${base.cell.join("×")}`);
  if (!same(base.anchor, skin.anchor)) out.push(`anchor (${skin.anchor.join(",")}) ≠ 基础 (${base.anchor.join(",")})`);
  if (!same(base.directions, skin.directions)) out.push("directions 与基础不同");
  if (!same(base.actions, skin.actions)) out.push(`动作名 ${skin.actions.join(",")} ≠ 基础 ${base.actions.join(",")}`);
  return out;
}

export interface PackedAtlas {
  /** Pack-relative paths. */
  readonly file: string;
  readonly frames: string;
  readonly width: number;
  readonly height: number;
}

/**
 * Writes the atlas as lossless WebP and the frame table with `image` pointing
 * at that WebP (same folder), both under content-hashed names, and removes
 * the resource's earlier builds. `table` must have passed validateFrameTable.
 */
export function packAtlas(outDir: string, stem: string, png: Buffer, table: Record<string, unknown>, profile: Profile, cwebp?: string, toDisplay = false): PackedAtlas {
  const source = pngSize(png);
  const target = toDisplay ? displayScaled(table, source) : { table, size: source };
  const fit = target.size.width === source.width ? profile : { ...profile, maxEdge: Math.max(target.size.width, target.size.height) };
  const image = toWebp(png, fit, cwebp);
  if (image.width !== target.size.width || image.height !== target.size.height) {
    throw new Error(`图集 ${basename(stem)} 转换后尺寸不对（应为 ${target.size.width}×${target.size.height}，得到 ${image.width}×${image.height}），检查 sprite_atlas 的 max_edge`);
  }
  const file = writeHashed(outDir, stem, "webp", image.data);
  const packed = { ...target.table, image: basename(file) };
  const frames = writeHashed(outDir, stem, "json", `${JSON.stringify(packed, null, 2)}\n`);
  pruneStale(outDir, stem, [file, frames]);
  return { file, frames, width: image.width, height: image.height };
}

/**
 * 缩到显示尺寸（总指挥 2026-12-29，pipeline 的 sprite_atlas_display_scale）：图格乘帧表的 scale、锚点四舍五入后夹在格内，
 * scale 改 1，图集尺寸同比缩；scale 没写或不小于 1 时原样。图格乘 scale 不是整数时报错（格线会错位）。
 * `table` 必须已过 validateFrameTable。
 */
export function displayScaled(table: Record<string, unknown>, size: Size): { readonly table: Record<string, unknown>; readonly size: Size } {
  const scale = typeof table.scale === "number" ? table.scale : 1;
  if (scale >= 1) return { table, size };
  const [cw, ch] = table.cell as [number, number];
  const [ax, ay] = table.anchor as [number, number];
  const w = cw * scale;
  const h = ch * scale;
  if (!Number.isInteger(w) || !Number.isInteger(h)) throw new Error(`帧表 ${String(table.id)}：图格 ${cw}×${ch} 乘显示比例 ${scale} 不是整数，缩不到显示尺寸`);
  const anchor = [Math.min(Math.round(ax * scale), w - 1), Math.min(Math.round(ay * scale), h - 1)];
  return { table: { ...table, cell: [w, h], anchor, scale: 1 }, size: { width: (size.width / cw) * w, height: (size.height / ch) * h } };
}
