import { execFile } from "node:child_process";
import { mkdir, rename, rm, stat } from "node:fs/promises";
import { dirname } from "node:path";
import { promisify } from "node:util";

const run = promisify(execFile);

/** Turns one source sound into the file the client plays. */
export type SoundEncoder = (source: string, target: string) => Promise<void>;

/**
 * Encodes with ffmpeg to MP3: every browser plays it, which is not true of
 * the Ogg Vorbis files the art comes in. Mono, moderate quality: these are
 * short effects heard over a game.
 */
/** The encoding arguments, recorded with each build so a change converts everything again. */
export const MP3_ARGS = ["-vn", "-ac", "1", "-codec:a", "libmp3lame", "-q:a", "6", "-f", "mp3"] as const;
/**
 * Music: mono at a fixed 64 kbit/s. It plays quietly under the game, so
 * stereo and a higher rate would double the download for little gain.
 */
export const MUSIC_ARGS = ["-vn", "-ac", "1", "-codec:a", "libmp3lame", "-b:a", "64k", "-f", "mp3"] as const;
/** A few minutes of music encode in seconds; a stuck ffmpeg is stopped after this. */
const FFMPEG_TIMEOUT_MS = 60_000;

/** An ffmpeg encoder with the given output arguments. */
function ffmpegWith(args: readonly string[]): SoundEncoder {
  return async (source, target) => {
    try {
      await run("ffmpeg", ["-y", "-loglevel", "error", "-i", source, ...args, target], { timeout: FFMPEG_TIMEOUT_MS });
    } catch (error: unknown) {
      throw new Error(ffmpegFailure(error), { cause: error });
    }
  };
}

export const ffmpegMp3: SoundEncoder = ffmpegWith(MP3_ARGS);
export const ffmpegMusic: SoundEncoder = ffmpegWith(MUSIC_ARGS);

/** Says why ffmpeg failed, with a hint when it is not installed at all or had to be stopped. */
export function ffmpegFailure(error: unknown): string {
  const failure = error as { code?: unknown; killed?: unknown; message?: unknown };
  if (failure.code === "ENOENT") return "ffmpeg was not found: is ffmpeg installed and on the PATH?";
  if (failure.killed === true) return `ffmpeg took longer than ${FFMPEG_TIMEOUT_MS / 1000} s and was stopped`;
  return error instanceof Error ? error.message : String(error);
}

async function modifiedAt(path: string): Promise<number | null> {
  try {
    return (await stat(path)).mtimeMs;
  } catch {
    return null;
  }
}

/**
 * Converts one sound unless the output is already newer than the input,
 * and reports whether it did. Written under a temporary name first, so an
 * interrupted run never leaves a cut-off file behind.
 */
export async function convertSound(source: string, target: string, encode: SoundEncoder, force = false): Promise<boolean> {
  const [sourceTime, targetTime] = await Promise.all([modifiedAt(source), modifiedAt(target)]);
  if (sourceTime === null) {
    throw new Error(`missing sound: ${source}`);
  }
  if (!force && targetTime !== null && targetTime >= sourceTime) {
    return false;
  }
  await mkdir(dirname(target), { recursive: true });
  const temporary = `${target}.tmp`;
  try {
    await encode(source, temporary);
    await rename(temporary, target);
  } catch (error: unknown) {
    await rm(temporary, { force: true });
    throw new Error(`cannot convert sound ${source}: ${error instanceof Error ? error.message : String(error)}`);
  }
  return true;
}
