import { existsSync, readdirSync, statSync } from "node:fs";
import { extname, join } from "node:path";
import { isHashedName } from "./hashname.ts";

/**
 * Upload order and headers for publishing the pack to object storage
 * (docs/architecture/assets.md §5; deploy/publish_packs.sh). Images first,
 * then frame tables and other data, then the skin manifests, manifest.json
 * last: when a manifest goes live, everything it names is already there.
 */

/** Content-hashed names never change content. */
export const IMMUTABLE_CACHE = "public, max-age=31536000, immutable";
/** Manifests and unhashed files (licenses, Flare conversions) are checked every time. */
export const REVALIDATE_CACHE = "no-cache";

const CONTENT_TYPES: Readonly<Record<string, string>> = {
  ".webp": "image/webp",
  ".png": "image/png",
  ".json": "application/json",
  ".txt": "text/plain; charset=utf-8",
};
const IMAGE_EXTS = new Set([".webp", ".png"]);
const ROOT_MANIFEST = "manifest.json";
const SKIN_MANIFEST = /^skins\/[^/]+\/manifest\.json$/;

export interface Upload {
  /** Path relative to the pack root; also the key under the bucket prefix. */
  readonly file: string;
  readonly cacheControl: string;
  readonly contentType: string;
}

/** Every file under `root`, pack-relative, skipping folders and files that start with "_" or ".". */
function listFiles(root: string, dir = ""): string[] {
  return readdirSync(join(root, dir))
    .filter((name) => !name.startsWith("_") && !name.startsWith("."))
    .sort()
    .flatMap((name) => {
      const rel = dir ? `${dir}/${name}` : name;
      return statSync(join(root, rel)).isDirectory() ? listFiles(root, rel) : [rel];
    });
}

function rank(file: string): number {
  if (file === ROOT_MANIFEST) return 3;
  if (SKIN_MANIFEST.test(file)) return 2;
  return IMAGE_EXTS.has(extname(file)) ? 0 : 1;
}

export function publishPlan(packRoot: string): Upload[] {
  if (!existsSync(join(packRoot, ROOT_MANIFEST))) throw new Error(`${packRoot} 没有 ${ROOT_MANIFEST}：先执行 make assets`);
  return listFiles(packRoot)
    .map((file) => ({ file, rank: rank(file) }))
    .sort((a, b) => a.rank - b.rank || (a.file < b.file ? -1 : a.file > b.file ? 1 : 0))
    .map(({ file, rank: r }) => ({
      file,
      cacheControl: r < 2 && isHashedName(file) ? IMMUTABLE_CACHE : REVALIDATE_CACHE,
      contentType: CONTENT_TYPES[extname(file)] ?? "application/octet-stream",
    }));
}
