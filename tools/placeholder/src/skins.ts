import { existsSync, readFileSync, readdirSync, rmSync, statSync } from "node:fs";
import { join } from "node:path";
import { scanArt } from "./art.ts";
import { ATLAS_TYPE, atlasSpec, displayScaled, specMismatch } from "./atlas.ts";
import type { LicenseRow } from "./licenses.ts";
import { type ManifestEntry, buildHash, collectArt, writePack } from "./manifest.ts";
import { packResource } from "./pack.ts";
import { parseResourceId } from "./resource-id.ts";
import { type PipelineConfig, pngSize, scalesToDisplay } from "./webp.ts";

/**
 * Whole-pack skins (docs/architecture/assets.md §6): art/_skins/<皮肤名>/ laid
 * out like art/ becomes packs/skins/<皮肤名>/manifest.json with only the IDs
 * the skin overrides. Entry paths (file, frames) are relative to the skin
 * folder skins/<皮肤名>/; the client adds that prefix when it lays skin entries
 * over base entries (P2-C21, web/src/assets/skin.ts). Each skin image needs its own ASSET_LICENSES.csv row `<ID>@<皮肤名>`.
 */

export const SKINS_PACK_DIR = "skins";
const SKIN_NAME = /^[a-z0-9][a-z0-9_-]*$/;

export const skinLicense = (id: string, skin: string): string => `${id}@${skin}`;

export interface SkinOptions {
  readonly outDir: string;
  readonly skinsDir: string | null;
  readonly base: readonly ManifestEntry[];
  readonly licenses: ReadonlyMap<string, LicenseRow>;
  readonly strict?: boolean;
  readonly pipeline: PipelineConfig;
  readonly cwebp?: string;
}

/** Rebuilds packs/skins/ from scratch; returns the problems found. */
export function buildSkins(options: SkinOptions): { errors: string[]; warnings: string[] } {
  const errors: string[] = [];
  const warnings: string[] = [];
  rmSync(join(options.outDir, SKINS_PACK_DIR), { recursive: true, force: true });
  if (!options.skinsDir || !existsSync(options.skinsDir)) return { errors, warnings };
  const base = new Map(options.base.map((e) => [e.id, e]));
  for (const skin of readdirSync(options.skinsDir).sort()) {
    const dir = join(options.skinsDir, skin);
    if (skin.startsWith("_") || skin.startsWith(".") || !statSync(dir).isDirectory()) continue;
    if (!SKIN_NAME.test(skin)) {
      errors.push(`皮肤目录名 ${skin} 只能用小写字母、数字、- 和 _`);
      continue;
    }
    buildSkin(skin, dir, base, options, errors, warnings);
  }
  return { errors, warnings };
}

function buildSkin(skin: string, dir: string, base: ReadonlyMap<string, ManifestEntry>, options: SkinOptions, errors: string[], warnings: string[]): void {
  const where = `皮肤 ${skin}`;
  for (const id of scanArt(dir).found.keys()) {
    if (!base.has(id)) errors.push(`${where}：${id} 不在基础清单里，皮肤只能覆盖已有的资源 ID`);
  }
  const toDisplay = (id: string): boolean => scalesToDisplay(options.pipeline, id);
  const art = collectArt(dir, options.licenses, options.strict ?? false, errors, warnings, (id) => skinLicense(id, skin), toDisplay);
  const prefix = `${SKINS_PACK_DIR}/${skin}/`;
  const entries: ManifestEntry[] = [];
  for (const [id, source] of art.sources) {
    const parsed = parseResourceId(id);
    const over = base.get(id);
    if (!parsed || !over) continue;
    const table = art.tables.get(id) ?? null;
    // 基础包里的怪物图集已缩到显示尺寸，皮肤按同样规则缩后再比规格。
    const packedTable = table !== null && toDisplay(id) ? displayScaled(table, pngSize(readFileSync(source.png))).table : table;
    const mismatch = shapeMismatch(options.outDir, over, packedTable);
    if (mismatch.length > 0) {
      errors.push(`${where}：${id} 与基础资源规格不一致：${mismatch.join("；")}`);
      continue;
    }
    const packed = packResource({ id: parsed, outDir: options.outDir, prefix, png: readFileSync(source.png), table, pipeline: options.pipeline, cwebp: options.cwebp });
    const rel = (path: string): string => path.slice(prefix.length);
    const paths = packed.frames === undefined ? { file: rel(packed.file) } : { file: rel(packed.file), frames: rel(packed.frames) };
    entries.push({ id, ...packed, ...paths, placeholder: false, license: skinLicense(id, skin) });
  }
  if (entries.length === 0) return;
  const skinRoot = join(options.outDir, prefix);
  writePack(skinRoot, { version: 1, skin, build: buildHash(skinRoot, entries), entries }, options.licenses);
}

/** Atlas over atlas with the same cell, anchor, directions and action names; single image over non-atlas. */
function shapeMismatch(outDir: string, base: ManifestEntry, table: Record<string, unknown> | null): string[] {
  const baseAtlas = base.type === ATLAS_TYPE && base.frames !== undefined;
  if (!table) return baseAtlas ? ["基础是 atlas 图集，皮肤缺帧表"] : [];
  if (!baseAtlas) return [`基础资源是 ${base.type}，不是 atlas 图集`];
  const baseTable = JSON.parse(readFileSync(join(outDir, base.frames!), "utf8")) as Record<string, unknown>;
  return specMismatch(atlasSpec(baseTable), atlasSpec(table));
}
