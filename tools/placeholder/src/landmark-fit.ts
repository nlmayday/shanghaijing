import { existsSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import { parse as parseYaml } from "yaml";
import { parseResourceId } from "./resource-id.ts";
import { pngSize } from "./webp.ts";

/**
 * Landmark fits (docs/architecture/assets.md §9): how the client places a
 * LANDMARK image on the ground. The numbers live in data/assets/landmark_fits.yaml;
 * the source size is read from the PNG; make assets writes the result into
 * the manifest entry as `fit`.
 */

const repoRoot = resolve(import.meta.dirname, "..", "..", "..");
export const LANDMARK_FITS_FILE = resolve(repoRoot, "data", "assets", "landmark_fits.yaml");
/** Source pixels per metre of ground width when the data file does not say: 2:1 isometric, one-metre diamond 96 px wide. */
export const DEFAULT_SRC_PX_PER_M = 96;

type Pair = readonly [number, number];

/** One row of the data file. */
export interface FitSource {
  readonly anchorPx: Pair;
  readonly shadowRadiiM: Pair;
  readonly srcPxPerM?: number;
  readonly shadowAlpha?: number;
}

/** The manifest entry's `fit` field. */
export interface LandmarkFit {
  readonly srcSizePx: Pair;
  readonly anchorPx: Pair;
  readonly srcPxPerM: number;
  readonly shadowRadiiM: Pair;
  readonly shadowAlpha?: number;
}

const FIELDS = new Set(["anchor_px", "shadow_radii_m", "src_px_per_m", "shadow_alpha"]);

export function isLandmarkId(id: string): boolean {
  return parseResourceId(id)?.assetType === "LANDMARK";
}

/** Parses the data file; a malformed row throws, naming the file, the ID and the field. */
export function parseLandmarkFits(text: string, file: string): Map<string, FitSource> {
  const doc = (parseYaml(text) ?? {}) as { fits?: unknown };
  const fits = new Map<string, FitSource>();
  if (doc.fits === undefined || doc.fits === null) return fits;
  if (!isRecord(doc.fits)) throw new Error(`${file}: fits 必须是资源 ID 到规格的映射`);
  for (const [id, raw] of Object.entries(doc.fits)) {
    if (!isLandmarkId(id)) throw new Error(`${file}: ${id} 不是 LANDMARK 资源 ID`);
    fits.set(id, parseRow(file, id, raw));
  }
  return fits;
}

/** Reads the data file; a missing file means no fits. */
export function loadLandmarkFits(file: string): Map<string, FitSource> {
  return existsSync(file) ? parseLandmarkFits(readFileSync(file, "utf8"), file) : new Map();
}

function parseRow(file: string, id: string, raw: unknown): FitSource {
  if (!isRecord(raw)) throw new Error(`${file}: ${id} 的规格必须是映射`);
  for (const key of Object.keys(raw)) if (!FIELDS.has(key)) throw new Error(`${file}: ${id} 有未知字段 ${key}`);
  const srcPxPerM = optionalNumber(file, id, raw, "src_px_per_m");
  const shadowAlpha = optionalNumber(file, id, raw, "shadow_alpha");
  return {
    anchorPx: pair(file, id, raw, "anchor_px"),
    shadowRadiiM: pair(file, id, raw, "shadow_radii_m"),
    ...(srcPxPerM === undefined ? {} : { srcPxPerM }),
    ...(shadowAlpha === undefined ? {} : { shadowAlpha }),
  };
}

function pair(file: string, id: string, raw: Record<string, unknown>, key: string): Pair {
  const v = raw[key];
  if (!Array.isArray(v) || v.length !== 2 || !v.every((n) => typeof n === "number" && Number.isFinite(n))) {
    throw new Error(`${file}: ${id} 的 ${key} 必须是两个数`);
  }
  return [v[0] as number, v[1] as number];
}

function optionalNumber(file: string, id: string, raw: Record<string, unknown>, key: string): number | undefined {
  const v = raw[key];
  if (v === undefined) return undefined;
  if (typeof v !== "number" || !Number.isFinite(v)) throw new Error(`${file}: ${id} 的 ${key} 必须是数`);
  return v;
}

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}

export interface FitInput {
  readonly fits: ReadonlyMap<string, FitSource>;
  /** Final art used by the pack: ID → source PNG path. */
  readonly art: ReadonlyMap<string, { readonly png: string }>;
  /** Resource IDs the map sources refer to (markers and props). */
  readonly mapIds: ReadonlySet<string>;
}

export interface FitResult {
  readonly byId: Map<string, LandmarkFit>;
  readonly errors: string[];
  readonly warnings: string[];
}

/**
 * Fits for the landmark images in the pack. Errors: a bad fit; a landmark
 * image a map places without a fit (the client could not draw it). Warnings:
 * a landmark image no map places yet without a fit; a fit without an image.
 */
export function resolveLandmarkFits(input: FitInput): FitResult {
  const byId = new Map<string, LandmarkFit>();
  const errors: string[] = [];
  const warnings: string[] = [];
  for (const [id, source] of input.fits) {
    const art = input.art.get(id);
    if (!art) {
      warnings.push(`地标规格 ${id} 没有对应的图（art/<类别>/${id}.png）：先不写进清单`);
      continue;
    }
    const fit = checkFit(id, source, pngSize(readFileSync(art.png)), errors);
    if (fit) byId.set(id, fit);
  }
  for (const id of input.art.keys()) {
    if (!isLandmarkId(id) || input.fits.has(id)) continue;
    if (input.mapIds.has(id)) errors.push(`地图摆了地标图 ${id}，但 data/assets/landmark_fits.yaml 没有它的规格：客户端画不出来`);
    else warnings.push(`地标图 ${id} 没有规格（data/assets/landmark_fits.yaml）；还没有地图摆它，先不管`);
  }
  return { byId, errors, warnings };
}

function checkFit(id: string, s: FitSource, size: { width: number; height: number }, errors: string[]): LandmarkFit | null {
  const before = errors.length;
  const [ax, ay] = s.anchorPx;
  if (ax < 0 || ay < 0 || ax >= size.width || ay >= size.height) {
    errors.push(`地标规格 ${id}：锚点 (${ax},${ay}) 不在图内（${size.width}×${size.height}）`);
  }
  const pxPerM = s.srcPxPerM ?? DEFAULT_SRC_PX_PER_M;
  if (!(pxPerM > 0)) errors.push(`地标规格 ${id}：src_px_per_m 必须大于 0`);
  if (!s.shadowRadiiM.every((r) => r > 0)) errors.push(`地标规格 ${id}：shadow_radii_m 两项都必须大于 0`);
  if (s.shadowAlpha !== undefined && !(s.shadowAlpha >= 0 && s.shadowAlpha <= 1)) errors.push(`地标规格 ${id}：shadow_alpha 必须在 0–1`);
  if (errors.length > before) return null;
  return {
    srcSizePx: [size.width, size.height],
    anchorPx: [ax, ay],
    srcPxPerM: pxPerM,
    shadowRadiiM: [s.shadowRadiiM[0], s.shadowRadiiM[1]],
    ...(s.shadowAlpha === undefined ? {} : { shadowAlpha: s.shadowAlpha }),
  };
}
