import { createHash } from "node:crypto";
import { existsSync, mkdirSync, readFileSync, readdirSync, statSync, writeFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { flareEntries, frameSize as spriteSize } from "./flare.ts";
import { type LicenseRow, parseLicenses } from "./licenses.ts";
import { renderPlaceholder } from "./placeholder.ts";
import type { FlareAlias } from "./registry.ts";
import { CATEGORY_SPECS, parseResourceId } from "./resource-id.ts";
import { type PipelineConfig, pngSize, profileFor, toWebp } from "./webp.ts";

const repoRoot = resolve(import.meta.dirname, "..", "..", "..");

/** Generated pack root; web/public/packs is in .gitignore. */
export const DEFAULT_OUT = resolve(repoRoot, "web", "public", "packs");
export const MANIFEST_FILE = "manifest.json";
export const LICENSES_FILE = "licenses.json";
/** License reference of every generated placeholder. */
export const PLACEHOLDER_LICENSE = "SHJ_PLACEHOLDER";

/** One resource the client loads by ID (docs/tasks/README.md §8). */
export interface ManifestEntry {
  readonly id: string;
  readonly type: string;
  /** Path relative to the pack root. */
  readonly file: string;
  readonly width: number;
  readonly height: number;
  readonly placeholder: boolean;
  /** resource_id of a row in ASSET_LICENSES.csv. */
  readonly license: string;
}

export interface Manifest {
  readonly version: 1;
  /** Content hash of the whole pack (16 hex digits); changes when any packed file changes. */
  readonly build?: string;
  readonly entries: readonly ManifestEntry[];
}

const REQUIRED: ReadonlyArray<[keyof ManifestEntry, "string" | "number" | "boolean"]> = [
  ["id", "string"],
  ["type", "string"],
  ["file", "string"],
  ["width", "number"],
  ["height", "number"],
  ["placeholder", "boolean"],
  ["license", "string"],
];

/** Every problem with the manifest; empty means it may be shipped. */
export function validateManifest(manifest: Manifest, packRoot: string, licenses: ReadonlyMap<string, LicenseRow>): string[] {
  const errors: string[] = [];
  const seen = new Set<string>();
  manifest.entries.forEach((e, i) => {
    const where = `条目 ${i}（${typeof e.id === "string" ? e.id : "无 id"}）`;
    const record = e as unknown as Record<string, unknown>;
    let complete = true;
    for (const [field, kind] of REQUIRED) {
      if (typeof record[field] !== kind || (kind === "string" && record[field] === "")) {
        errors.push(`${where}：缺字段 ${field} 或类型不是 ${kind}`);
        complete = false;
      }
    }
    if (!complete) return;
    if (seen.has(e.id)) errors.push(`${where}：资源 ID 重复`);
    seen.add(e.id);
    if (e.width <= 0 || e.height <= 0) errors.push(`${where}：尺寸必须为正`);
    if (!existsSync(join(packRoot, e.file))) errors.push(`${where}：文件 ${e.file} 不存在`);
    if (!licenses.has(e.license)) errors.push(`${where}：许可引用 ${e.license} 在 ASSET_LICENSES.csv 里找不到`);
  });
  return errors;
}

export interface BuildOptions {
  readonly ids: readonly string[];
  readonly outDir: string;
  /** art/ with art/<类别>/<资源ID>.png; null or missing means no final art yet. */
  readonly artDir: string | null;
  readonly licensesFile: string;
  /** The Flare pack built by tools/assetpack (outDir/flare), or null to leave sprites out. */
  readonly flareDir: string | null;
  /**
   * Strict mode (ASSETS_STRICT=1, used by the public-repo and license gates):
   * art without an ASSET_LICENSES.csv row fails the build. Otherwise it is
   * skipped with a warning and the placeholder stays (decision d7).
   */
  readonly strict?: boolean;
  /** Sprites of ours that borrow a converted Flare sprite; each needs its own ASSET_LICENSES.csv row. */
  readonly aliases?: readonly FlareAlias[];
  /** Image conversion settings (data/assets/pipeline.yaml). */
  readonly pipeline: PipelineConfig;
  /** cwebp path; default is found by resolveCwebp. */
  readonly cwebp?: string;
}

export interface BuildResult {
  readonly manifest: Manifest;
  readonly errors: string[];
  readonly warnings: string[];
}

/** Strict only when ASSETS_STRICT=1. */
export function strictFromEnv(env: Readonly<Record<string, string | undefined>>): boolean {
  return env.ASSETS_STRICT === "1";
}

/**
 * Writes placeholders (or final art, when art/ has the ID) for every
 * registered ID, adds the Flare sprites, then the manifest and the license
 * table, and validates the result.
 */
export async function buildAssets(options: BuildOptions): Promise<BuildResult> {
  const licenses = parseLicenses(readFileSync(options.licensesFile, "utf8"));
  const errors: string[] = [];
  const warnings: string[] = [];
  const art = options.artDir ? scanArt(options.artDir) : new Map<string, string>();
  for (const [id, path] of [...art]) {
    if (licenses.has(id) || options.strict) continue;
    warnings.push(`跳过未登记许可的美术图 ${id}（${path}）：ASSET_LICENSES.csv 没有这一行，先用占位`);
    art.delete(id);
  }
  const ids = [...new Set([...options.ids, ...art.keys()])].sort();
  const entries: ManifestEntry[] = [];
  const aliasById = new Map((options.aliases ?? []).map((a) => [a.id, a]));
  for (const id of ids) {
    const parsed = parseResourceId(id);
    if (!parsed) {
      errors.push(`不是合法资源 ID：${id}`);
      continue;
    }
    const spec = CATEGORY_SPECS[parsed.assetType];
    const alias = aliasEntry(id, aliasById.get(id), options.flareDir, art.has(id));
    if (alias) {
      entries.push(alias);
      continue;
    }
    const source = art.get(id);
    const png = source ? readFileSync(source) : renderPlaceholder(parsed).png;
    const keepPng = options.pipeline.keepPng.some((e) => e.id === id);
    const stem = `${spec.kind}s/${id}`;
    mkdirSync(dirname(join(options.outDir, stem)), { recursive: true });
    let file = `${stem}.png`;
    let size = source || keepPng ? pngSize(png) : { width: spec.width, height: spec.height };
    if (keepPng) {
      writeFileSync(join(options.outDir, file), png);
    } else {
      const image = toWebp(png, profileFor(options.pipeline, parsed.assetType), options.cwebp);
      file = `${stem}.webp`;
      size = image;
      writeFileSync(join(options.outDir, file), image.data);
    }
    entries.push({
      id,
      type: spec.kind,
      file,
      width: size.width,
      height: size.height,
      placeholder: !source,
      license: source ? id : PLACEHOLDER_LICENSE,
    });
  }
  if (options.flareDir && existsSync(join(options.flareDir, MANIFEST_FILE))) {
    const flare = flareEntries(options.flareDir, "flare");
    errors.push(...flare.errors);
    entries.push(...flare.entries);
  }
  errors.push(...validateManifest({ version: 1, entries }, options.outDir, licenses));
  const manifest: Manifest = { version: 1, build: buildHash(options.outDir, entries), entries };
  mkdirSync(options.outDir, { recursive: true });
  writeFileSync(join(options.outDir, MANIFEST_FILE), `${JSON.stringify(manifest, null, 2)}\n`);
  const used = [...new Set(entries.map((e) => e.license))].sort().flatMap((ref) => {
    const row = licenses.get(ref);
    return row ? [row] : [];
  });
  writeFileSync(join(options.outDir, LICENSES_FILE), `${JSON.stringify(used, null, 2)}\n`);
  return { manifest, errors, warnings };
}

/**
 * A sprite of ours drawn from a converted Flare sprite: only while there is no
 * final art and the Flare pack has the file; otherwise null and the generated
 * placeholder stays. The licence is the ID's own ASSET_LICENSES.csv row.
 */
function aliasEntry(id: string, alias: FlareAlias | undefined, flareDir: string | null, hasArt: boolean): ManifestEntry | null {
  if (!alias || hasArt || !flareDir || !existsSync(join(flareDir, alias.path))) return null;
  const size = spriteSize(join(flareDir, alias.path));
  if (size.width <= 0 || size.height <= 0) return null;
  return { id, type: "sprite", file: `flare/${alias.path}`, width: size.width, height: size.height, placeholder: true, license: id };
}

/** Final art: art/<类别>/<资源ID>.png, skipping candidate folders (_*) and acceptance sheets. */
function scanArt(artDir: string): Map<string, string> {
  const found = new Map<string, string>();
  if (!existsSync(artDir)) return found;
  for (const category of readdirSync(artDir).sort()) {
    const dir = join(artDir, category);
    if (category.startsWith("_") || category.startsWith(".") || !statSync(dir).isDirectory()) continue;
    for (const name of readdirSync(dir).sort()) {
      const id = name.endsWith(".png") ? name.slice(0, -4) : "";
      if (parseResourceId(id)) found.set(id, join(dir, name));
    }
  }
  return found;
}

/**
 * Hash of every listed file's content (and the Flare pack manifest, which
 * names the hash of each sheet), so the client can tell a stale cache.
 */
function buildHash(outDir: string, entries: readonly ManifestEntry[]): string {
  const flareManifest = `flare/${MANIFEST_FILE}`;
  const files = [...entries.map((e) => e.file), ...(existsSync(join(outDir, flareManifest)) ? [flareManifest] : [])].sort();
  const h = createHash("sha256");
  for (const file of files) {
    const path = join(outDir, file);
    const content = existsSync(path) ? readFileSync(path) : Buffer.alloc(0);
    h.update(`${file}\t${createHash("sha256").update(content).digest("hex")}\n`);
  }
  return h.digest("hex").slice(0, 16);
}

export interface PlaceholderReport {
  readonly total: number;
  readonly placeholders: readonly string[];
}

/** `make assets-report`: which resources are still placeholders. */
export function placeholderReport(manifest: Manifest): PlaceholderReport {
  return {
    total: manifest.entries.length,
    placeholders: manifest.entries
      .filter((e) => e.placeholder)
      .map((e) => e.id)
      .sort(),
  };
}
