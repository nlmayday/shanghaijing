import { createHash } from "node:crypto";
import { existsSync, mkdirSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { basename, dirname, join } from "node:path";

/**
 * Content-hashed file names for the asset pack (docs/architecture/assets.md §5):
 * <ID>.<hash8>.<ext>, hash8 = first 8 hex digits of the SHA-256 of the bytes
 * written. Same content, same name; such files can be cached forever.
 * manifest.json and licenses.json keep their plain names.
 */

export const HASH_LENGTH = 8;

export function hash8(data: Buffer | string): string {
  return createHash("sha256").update(data).digest("hex").slice(0, HASH_LENGTH);
}

/** True for a name of the form <anything>.<8 hex>.<ext>. */
export function isHashedName(name: string): boolean {
  return /\.[0-9a-f]{8}\.[a-z0-9]+$/.test(name);
}

/**
 * Writes `data` to <outDir>/<stem>.<hash8>.<ext> and returns that path
 * relative to outDir. `stem` is the pack-relative path without extension,
 * e.g. "icons/SKL_QMJA1_DEFAULT_ICON_V001".
 */
export function writeHashed(outDir: string, stem: string, ext: string, data: Buffer | string): string {
  const file = `${stem}.${hash8(data)}.${ext}`;
  mkdirSync(dirname(join(outDir, file)), { recursive: true });
  writeFileSync(join(outDir, file), data);
  return file;
}

const escape = (s: string): string => s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");

/**
 * Removes earlier builds of one resource from the folder of `stem`: files
 * named <ID>.<ext> or <ID>.<hash8>.<ext> (webp, png, json) other than `keep`
 * (pack-relative paths). Other resources' files are never touched.
 */
export function pruneStale(outDir: string, stem: string, keep: readonly string[]): void {
  const dir = join(outDir, dirname(stem));
  if (!existsSync(dir)) return;
  const pattern = new RegExp(`^${escape(basename(stem))}(\\.[0-9a-f]{${HASH_LENGTH}})?\\.(webp|png|json)$`);
  const kept = new Set(keep.map((f) => basename(f)));
  for (const name of readdirSync(dir)) {
    if (pattern.test(name) && !kept.has(name)) rmSync(join(dir, name), { force: true });
  }
}
