import { mkdir, rename, rm, stat } from "node:fs/promises";
import { dirname } from "node:path";
import sharp from "sharp";

/** Largest sprite sheet we are willing to decode, in pixels. */
const MAX_INPUT_PIXELS = 64_000_000;

export interface ImageSize {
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

/** Reads the pixel size of an image without decoding it. */
export async function imageSize(source: string): Promise<ImageSize> {
  try {
    const { width, height } = await sharp(source, { limitInputPixels: MAX_INPUT_PIXELS }).metadata();
    if (!width || !height) throw new Error("image has no size");
    return { width, height };
  } catch (error: unknown) {
    throw new Error(`cannot read image ${source}: ${describe(error)}`);
  }
}

/**
 * Converts one image to WebP unless the output is already newer than the
 * input. Returns true when a conversion happened. The file is written under
 * a temporary name first, so an interrupted run never leaves a truncated
 * image that later runs would mistake for an up-to-date one.
 */
/**
 * WebP settings beside the quality. Alpha 90 keeps edges clean; effort 6
 * is slower to build and smaller to download, which is the side that matters.
 */
export const WEBP_SETTINGS = { alphaQuality: 90, effort: 6 } as const;

export async function convertToWebp(source: string, target: string, quality: number, force = false): Promise<boolean> {
  const [sourceTime, targetTime] = await Promise.all([modifiedAt(source), modifiedAt(target)]);
  if (sourceTime === null) {
    throw new Error(`missing image: ${source}`);
  }
  if (!force && targetTime !== null && targetTime >= sourceTime) {
    return false;
  }
  await mkdir(dirname(target), { recursive: true });
  const temporary = `${target}.tmp`;
  try {
    await sharp(source, { limitInputPixels: MAX_INPUT_PIXELS })
      .webp({ quality, ...WEBP_SETTINGS })
      .toFile(temporary);
    await rename(temporary, target);
  } catch (error: unknown) {
    await rm(temporary, { force: true });
    throw new Error(`cannot convert image ${source}: ${describe(error)}`);
  }
  return true;
}

/**
 * Runs tasks with at most `limit` in flight. After the first failure no
 * further task is started; the tasks already running are allowed to
 * finish, so nothing is still writing when the failure is reported. Every
 * failure is reported: one as it is, several together in one error.
 */
export async function runPool<T>(items: readonly T[], limit: number, task: (item: T) => Promise<void>): Promise<void> {
  let next = 0;
  const failures: unknown[] = [];
  const worker = async (): Promise<void> => {
    while (failures.length === 0 && next < items.length) {
      const item = items[next++] as T;
      try {
        await task(item);
      } catch (error: unknown) {
        failures.push(error);
      }
    }
  };
  await Promise.all(Array.from({ length: Math.min(limit, items.length) }, worker));
  if (failures.length === 1) throw failures[0];
  if (failures.length > 1) {
    throw new AggregateError(failures, `${failures.length} tasks failed:\n${failures.map(describe).join("\n")}`);
  }
}
