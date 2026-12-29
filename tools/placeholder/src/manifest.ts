import { createHash } from "node:crypto";
import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { type ArtSource, loadFrameTable, scanArt } from "./art.ts";
import { flareEntries, frameSize as spriteSize } from "./flare.ts";
import { type FitSource, type LandmarkFit, resolveLandmarkFits } from "./landmark-fit.ts";
import { type LicenseRow, parseLicenses } from "./licenses.ts";
import { packResource } from "./pack.ts";
import { renderPlaceholder } from "./placeholder.ts";
import type { FlareAlias } from "./registry.ts";
import { parseResourceId } from "./resource-id.ts";
import { buildSkins } from "./skins.ts";
import { type SpriteAlias, applySpriteAliases } from "./sprite-alias.ts";
import { type PipelineConfig, scalesToDisplay } from "./webp.ts";

const repoRoot = resolve(import.meta.dirname, "..", "..", "..");

/** Generated pack root; web/public/packs is in .gitignore. */
export const DEFAULT_OUT = resolve(repoRoot, "web", "public", "packs");
export const MANIFEST_FILE = "manifest.json";
export const LICENSES_FILE = "licenses.json";
/** License reference of every generated placeholder. */
export const PLACEHOLDER_LICENSE = "SHJ_PLACEHOLDER";
/** Skin sources under art/ (docs/architecture/assets.md §6): art/_skins/<皮肤名>/<类别>/<资源ID>.png. */
export const SKINS_ART_DIR = "_skins";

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
  /** Atlases only (type "atlas" from art/sprites): the frame table, relative to the pack root. */
  readonly frames?: string;
  /** LANDMARK images with final art: how the client places them (data/assets/landmark_fits.yaml, docs/architecture/assets.md §9). */
  readonly fit?: LandmarkFit;
}

export interface Manifest {
  readonly version: 1;
  /** Skin manifests only (packs/skins/<皮肤名>/manifest.json): the skin's name. */
  readonly skin?: string;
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
    if (record.frames !== undefined && (typeof e.frames !== "string" || !existsSync(join(packRoot, e.frames)))) {
      errors.push(`${where}：帧表 ${String(record.frames)} 不存在`);
    }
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
  /** Derived sprite IDs that show another ID's art (data/assets/registry.yaml sprite_aliases, docs/architecture/assets.md §7). */
  readonly spriteAliases?: readonly SpriteAlias[];
  /** Image conversion settings (data/assets/pipeline.yaml). */
  readonly pipeline: PipelineConfig;
  /** cwebp path; default is found by resolveCwebp. */
  readonly cwebp?: string;
  /** Skin sources; default <artDir>/_skins. */
  readonly skinsDir?: string | null;
  /** Landmark fits (data/assets/landmark_fits.yaml); written into the entries of landmark images with final art. */
  readonly landmarkFits?: ReadonlyMap<string, FitSource>;
  /** Resource IDs the maps refer to: a landmark image placed by a map without a fit fails the build. */
  readonly mapIds?: ReadonlySet<string>;
}

export interface BuildResult {
  readonly manifest: Manifest;
  readonly errors: string[];
  readonly warnings: string[];
}

/** Lets pending I/O callbacks and timers run before the next heavy step. */
function yieldToEventLoop(): Promise<void> {
  return new Promise((resolve) => setImmediate(resolve));
}

/** Strict only when ASSETS_STRICT=1. */
export function strictFromEnv(env: Readonly<Record<string, string | undefined>>): boolean {
  return env.ASSETS_STRICT === "1";
}

interface Art {
  readonly sources: Map<string, ArtSource>;
  /** Validated frame tables of the atlases among `sources`. */
  readonly tables: Map<string, Record<string, unknown>>;
}

/**
 * Final art to use: scanned, without unlicensed images (skipped with a
 * warning unless strict) and without atlases whose frame table is invalid
 * (an error: the build fails, naming the ID and the reason).
 */
export function collectArt(artDir: string | null, licenses: ReadonlyMap<string, unknown>, strict: boolean, errors: string[], warnings: string[], licenseOf = (id: string): string => id, toDisplay = (_id: string): boolean => false): Art {
  const scan = artDir ? scanArt(artDir) : { found: new Map<string, ArtSource>(), warnings: [] };
  warnings.push(...scan.warnings);
  const sources = new Map(scan.found);
  const tables = new Map<string, Record<string, unknown>>();
  for (const [id, source] of [...sources]) {
    if (!licenses.has(licenseOf(id)) && !strict) {
      warnings.push(`跳过未登记许可的美术图 ${id}（${source.png}）：ASSET_LICENSES.csv 没有 ${licenseOf(id)} 这一行，先用占位`);
      sources.delete(id);
      continue;
    }
    const loaded = loadFrameTable(source, toDisplay(id));
    errors.push(...loaded.errors);
    if (loaded.errors.length > 0) sources.delete(id);
    else if (loaded.table) tables.set(id, loaded.table);
  }
  return { sources, tables };
}

/**
 * Writes placeholders (or final art, when art/ has the ID) for every
 * registered ID, adds the Flare sprites, then the manifest and the license
 * table, validates the result, and builds the skins.
 */
export async function buildAssets(options: BuildOptions): Promise<BuildResult> {
  const licenses = parseLicenses(readFileSync(options.licensesFile, "utf8"));
  const errors: string[] = [];
  const warnings: string[] = [];
  const art = collectArt(options.artDir, licenses, options.strict ?? false, errors, warnings, undefined, (id) => scalesToDisplay(options.pipeline, id));
  const fits = resolveLandmarkFits({ fits: options.landmarkFits ?? new Map(), art: art.sources, mapIds: options.mapIds ?? new Set() });
  errors.push(...fits.errors);
  warnings.push(...fits.warnings);
  const ids = [...new Set([...options.ids, ...art.sources.keys()])].sort();
  const entries: ManifestEntry[] = [];
  const aliasById = new Map((options.aliases ?? []).map((a) => [a.id, a]));
  const spriteAliases = options.spriteAliases ?? [];
  const derived = new Set(spriteAliases.map((a) => a.id));
  // A derived ID with art or a Flare mapping of its own is a real asset: kept, and reported as a conflict below.
  const real = new Set([...derived].filter((id) => art.sources.has(id) || aliasById.has(id)));
  for (const id of ids) {
    if (derived.has(id) && !real.has(id)) continue; // no placeholder: the alias entry is added after the real ones
    // Packing is synchronous CPU work (PNG, WebP, atlas); give the event loop a
    // turn per resource so a host (the vitest worker's RPC) is never starved.
    await yieldToEventLoop();
    const parsed = parseResourceId(id);
    if (!parsed) {
      errors.push(`不是合法资源 ID：${id}`);
      continue;
    }
    const alias = aliasEntry(id, aliasById.get(id), options.flareDir, art.sources.has(id));
    if (alias) {
      entries.push(alias);
      continue;
    }
    const source = art.sources.get(id);
    try {
      const packed = packResource({
        id: parsed,
        outDir: options.outDir,
        prefix: "",
        png: source ? readFileSync(source.png) : renderPlaceholder(parsed).png,
        table: art.tables.get(id) ?? null,
        pipeline: options.pipeline,
        cwebp: options.cwebp,
        finalArt: source !== undefined,
      });
      const fit = source ? fits.byId.get(id) : undefined;
      entries.push({ id, ...packed, placeholder: !source, license: source ? id : PLACEHOLDER_LICENSE, ...(fit ? { fit } : {}) });
    } catch (error) {
      if (!art.tables.has(id)) throw error;
      errors.push(`图集 ${id}：${error instanceof Error ? error.message : String(error)}`);
    }
  }
  if (options.flareDir && existsSync(join(options.flareDir, MANIFEST_FILE))) {
    const flare = flareEntries(options.flareDir, "flare");
    errors.push(...flare.errors);
    entries.push(...flare.entries);
  }
  const realIds = new Set([...real, ...entries.filter((e) => derived.has(e.id)).map((e) => e.id)]);
  const aliased = applySpriteAliases(entries, spriteAliases, realIds);
  errors.push(...aliased.errors);
  entries.splice(0, entries.length, ...aliased.entries);
  errors.push(...validateManifest({ version: 1, entries }, options.outDir, licenses));
  const manifest: Manifest = { version: 1, build: buildHash(options.outDir, entries), entries };
  writePack(options.outDir, manifest, licenses);
  const skins = buildSkins({ ...options, skinsDir: skinsDirOf(options), base: entries, licenses });
  errors.push(...skins.errors);
  warnings.push(...skins.warnings);
  return { manifest, errors, warnings };
}

function skinsDirOf(options: BuildOptions): string | null {
  if (options.skinsDir !== undefined) return options.skinsDir;
  return options.artDir ? join(options.artDir, SKINS_ART_DIR) : null;
}

/** Writes <dir>/manifest.json and <dir>/licenses.json (the licence rows the entries use). */
export function writePack(dir: string, manifest: Manifest, licenses: ReadonlyMap<string, LicenseRow>): void {
  mkdirSync(dir, { recursive: true });
  writeFileSync(join(dir, MANIFEST_FILE), `${JSON.stringify(manifest, null, 2)}\n`);
  const used = [...new Set(manifest.entries.map((e) => e.license))].sort().flatMap((ref) => {
    const row = licenses.get(ref);
    return row ? [row] : [];
  });
  writeFileSync(join(dir, LICENSES_FILE), `${JSON.stringify(used, null, 2)}\n`);
}

/**
 * A sprite of ours drawn from a converted Flare sprite: only while there is no
 * final art and the Flare pack has the file; otherwise null and the generated
 * placeholder stays. The licence is the alias row (the ID's own row unless the registry names a Flare row).
 */
function aliasEntry(id: string, alias: FlareAlias | undefined, flareDir: string | null, hasArt: boolean): ManifestEntry | null {
  if (!alias || hasArt || !flareDir || !existsSync(join(flareDir, alias.path))) return null;
  const size = spriteSize(join(flareDir, alias.path));
  if (size.width <= 0 || size.height <= 0) return null;
  return { id, type: "sprite", file: `flare/${alias.path}`, width: size.width, height: size.height, placeholder: true, license: alias.license };
}

/**
 * Hash of every listed file's content (and the Flare pack manifest, which
 * names the hash of each sheet), so the client can tell a stale cache.
 */
export function buildHash(outDir: string, entries: readonly ManifestEntry[]): string {
  const flareManifest = `flare/${MANIFEST_FILE}`;
  const listed = entries.flatMap((e) => (e.frames ? [e.file, e.frames] : [e.file]));
  const files = [...listed, ...(existsSync(join(outDir, flareManifest)) ? [flareManifest] : [])].sort();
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
