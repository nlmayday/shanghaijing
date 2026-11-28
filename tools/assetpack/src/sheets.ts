import { createHash } from "node:crypto";
import { mkdir, rename, rm, stat } from "node:fs/promises";
import { basename, dirname } from "node:path";
import sharp from "sharp";
import { WEBP_SETTINGS } from "./images.ts";
import { LAYOUT_VERSION, type SheetPlan } from "./regroup.ts";

/** Largest source sheet we are willing to decode, in pixels (the biggest Flare sheet is 6144x6144). */
const MAX_INPUT_PIXELS = 64_000_000;
const CHANNELS = 4;

/** A new sheet and where it is written. */
export interface SheetJob {
  readonly plan: SheetPlan;
  readonly target: string;
}

interface Raw {
  readonly data: Buffer;
  readonly width: number;
  readonly height: number;
}

async function modifiedAt(path: string): Promise<number | null> {
  try {
    return (await stat(path)).mtimeMs;
  } catch {
    return null;
  }
}

function describe(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

async function decode(path: string): Promise<Raw> {
  try {
    const { data, info } = await sharp(path, { limitInputPixels: MAX_INPUT_PIXELS }).ensureAlpha().raw().toBuffer({ resolveWithObject: true });
    return { data, width: info.width, height: info.height };
  } catch (error: unknown) {
    throw new Error(`cannot read image ${path}: ${describe(error)}`);
  }
}

/** Copies the plan's pieces, row by row, into a transparent canvas. */
function compose(plan: SheetPlan, sources: readonly Raw[], names: readonly string[]): Buffer {
  const canvas = Buffer.alloc(plan.width * plan.height * CHANNELS);
  for (const piece of plan.pieces) {
    const src = sources[piece.source];
    if (!src) throw new Error(`${plan.name}: no source sheet ${piece.source}`);
    if (piece.sx < 0 || piece.sy < 0 || piece.sx + piece.width > src.width || piece.sy + piece.height > src.height) {
      throw new Error(`${plan.name}: a piece reaches outside ${names[piece.source] ?? "its source"}`);
    }
    const rowBytes = piece.width * CHANNELS;
    for (let row = 0; row < piece.height; row++) {
      const from = ((piece.sy + row) * src.width + piece.sx) * CHANNELS;
      const to = ((piece.dy + row) * plan.width + piece.dx) * CHANNELS;
      src.data.copy(canvas, to, from, from + rowBytes);
    }
  }
  return canvas;
}

/**
 * What a sheet was cut to: its layout, the layout code's version and the
 * names of the images it was cut from. A sheet whose recorded plan differs
 * is stale even when it is newer than its sources: the frame table that
 * points into it has moved. Source names only, so the hash is the same
 * wherever the checkout lives.
 */
export function planHash(plan: SheetPlan, sources: readonly string[]): string {
  const material = JSON.stringify({ layout: LAYOUT_VERSION, plan, sources: sources.map((path) => basename(path)) });
  return createHash("sha256").update(material).digest("hex").slice(0, 16);
}

/**
 * Whether every target exists, is newer than every source and was cut to
 * the plan asked for now (as recorded in `plans`).
 */
async function upToDate(sources: readonly string[], jobs: readonly SheetJob[], plans: ReadonlyMap<string, string>): Promise<boolean> {
  if (!jobs.every((job) => plans.get(job.target) === planHash(job.plan, sources))) return false;
  const sourceTimes = await Promise.all(sources.map(modifiedAt));
  sources.forEach((path, i) => {
    if (sourceTimes[i] === null) throw new Error(`missing image: ${path}`);
  });
  const newestSource = Math.max(...sourceTimes.map((t) => t ?? 0));
  const targetTimes = await Promise.all(jobs.map((job) => modifiedAt(job.target)));
  return targetTimes.every((t) => t !== null && t >= newestSource);
}

/**
 * Writes the new sheets of one sprite, cut from its original sheets,
 * unless they are already newer than those and cut to the same plan (or
 * `force` says otherwise). `plans` records, by target, the plan each sheet
 * was cut to; it is read to decide and updated with what was written.
 * Each source is decoded once for all its sheets. Files are written under
 * a temporary name first, so an interrupted run leaves no cut-off sheet.
 * Returns whether anything was written.
 */
export async function renderSheets(
  sources: readonly string[],
  jobs: readonly SheetJob[],
  quality: number,
  force = false,
  plans: Map<string, string> = new Map(),
): Promise<boolean> {
  if (!force && (await upToDate(sources, jobs, plans))) {
    return false;
  }
  const raws = await Promise.all(sources.map(decode));
  for (const job of jobs) {
    const canvas = compose(job.plan, raws, sources);
    await mkdir(dirname(job.target), { recursive: true });
    const temporary = `${job.target}.tmp`;
    try {
      await sharp(canvas, { raw: { width: job.plan.width, height: job.plan.height, channels: CHANNELS } })
        .webp({ quality, ...WEBP_SETTINGS })
        .toFile(temporary);
      await rename(temporary, job.target);
    } catch (error: unknown) {
      await rm(temporary, { force: true });
      throw new Error(`cannot write sheet ${job.target}: ${describe(error)}`);
    }
    plans.set(job.target, planHash(job.plan, sources));
  }
  return true;
}
