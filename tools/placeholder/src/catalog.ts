import { existsSync, readFileSync, readdirSync, statSync } from "node:fs";
import { join } from "node:path";
import { SPRITES_CATEGORY } from "./art.ts";
import { collectReferences, loadTexts, nameLookup } from "./catalog-refs.ts";
import { MANIFEST_FILE, type Manifest, type ManifestEntry } from "./manifest.ts";
import { type ResourceId, parseResourceId } from "./resource-id.ts";
import { SKINS_PACK_DIR } from "./skins.ts";

/**
 * 资源总表 art/CATALOG.csv（make asset-catalog，docs/architecture/assets.md §8）：
 * 每个资源 ID 一行，写明中文名、用在哪、现在跑的是哪张图、定稿源文件和工作目录在哪。
 * 全部由配置、地图、资源清单增量、文案表、art/ 与 make assets 产出的资源包推出，不手填。
 * 只写仓库相对路径。
 */

export const CATALOG_FILE = "CATALOG.csv";
/** Work folders of each ID (docs/architecture/assets.md §3). */
const SRC_DIR = "_src";
const PROMPT_FILE = "prompt.md";
const FLARE_PREFIX = "flare/";

export const STATUS = { final: "正式原创", flare: "Flare 临时", placeholder: "生成占位", missing: "缺图" } as const;

export interface CatalogPaths {
  /** Repository root; every path in the table is relative to it. */
  readonly root: string;
  readonly configDir: string;
  readonly mapsDir: string;
  /** data/assets/registry.yaml */
  readonly extrasFile: string;
  /** web/src/i18n/locales */
  readonly localesDir: string;
  /** art/ (written as "art/..." in the table) */
  readonly artDir: string;
  /** The built pack (web/public/packs) with manifest.json. */
  readonly packDir: string;
}

export interface CatalogRow {
  readonly id: string;
  readonly name: string;
  readonly category: string;
  readonly usedIn: string;
  readonly status: string;
  readonly runtimeFile: string;
  readonly finalSource: string;
  readonly workDir: string;
  readonly license: string;
  readonly skins: string;
}

const HEADERS: ReadonlyArray<[keyof CatalogRow, string]> = [
  ["id", "资源ID"],
  ["name", "中文名"],
  ["category", "类别"],
  ["usedIn", "用在哪"],
  ["status", "状态"],
  ["runtimeFile", "当前运行文件"],
  ["finalSource", "定稿源文件"],
  ["workDir", "工作目录"],
  ["license", "许可行"],
  ["skins", "皮肤"],
];

const DOMAIN_CATEGORY: Readonly<Record<string, string>> = {
  MON: "怪物",
  CHR: "人物",
  SKL: "技能",
  EQP: "物品",
  SOL: "兽魂",
  ENV: "场景",
  VFX: "特效",
  UI: "界面",
  CIN: "过场",
};

/** 类别按 ID 的域与资产类型。 */
export function categoryOf(p: ResourceId): string {
  if (p.domain === "CHR" && p.object.startsWith("NPC")) return "NPC";
  if (p.domain === "ENV" && (p.assetType === "ATLAS" || p.assetType === "GROUND" || p.assetType === "TILESET")) return "地图地面";
  if (p.domain === "ENV" && p.assetType === "LANDMARK") return "地标";
  if ((p.domain === "SKL" || p.domain === "EQP") && p.assetType === "ICON") return p.domain === "SKL" ? "技能图标" : "物品图标";
  return DOMAIN_CATEGORY[p.domain] ?? p.domain;
}

/** 状态：清单里没有 → 缺图；指向 Flare 包 → Flare 临时；不是占位 → 正式原创；其余 → 生成占位。 */
export function statusOf(entry: ManifestEntry | undefined): string {
  if (!entry) return STATUS.missing;
  if (entry.file.startsWith(FLARE_PREFIX)) return STATUS.flare;
  return entry.placeholder ? STATUS.placeholder : STATUS.final;
}

function readManifest(file: string): Manifest {
  return JSON.parse(readFileSync(file, "utf8")) as Manifest;
}

/** art/<类别>/<ID>.png (and art/sprites/<ID>.json) per ID, as repo-relative "art/..." paths. */
function scanFinalArt(artDir: string): Map<string, string[]> {
  const found = new Map<string, string[]>();
  if (!existsSync(artDir)) return found;
  for (const category of readdirSync(artDir).sort()) {
    const dir = join(artDir, category);
    if (category.startsWith("_") || category.startsWith(".") || !statSync(dir).isDirectory()) continue;
    for (const name of readdirSync(dir).sort()) {
      const id = name.endsWith(".png") ? name.slice(0, -4) : "";
      if (!parseResourceId(id)) continue;
      const hasTable = existsSync(join(dir, `${id}.json`));
      const note = hasTable ? "+json" : category === SPRITES_CATEGORY ? "（缺帧表）" : "";
      found.set(id, [...(found.get(id) ?? []), `art/${category}/${name}${note}`]);
    }
  }
  return found;
}

/** packs/skins/<皮肤名>/manifest.json: ID → ["skins/<皮肤名>", ...]. */
function scanSkins(packDir: string): Map<string, string[]> {
  const out = new Map<string, string[]>();
  const dir = join(packDir, SKINS_PACK_DIR);
  if (!existsSync(dir)) return out;
  for (const skin of readdirSync(dir).sort()) {
    const file = join(dir, skin, MANIFEST_FILE);
    if (!existsSync(file)) continue;
    for (const e of readManifest(file).entries) out.set(e.id, [...(out.get(e.id) ?? []), `${SKINS_PACK_DIR}/${skin}`]);
  }
  return out;
}

function workDirOf(artDir: string, id: string): string {
  const dir = join(artDir, SRC_DIR, id);
  if (!existsSync(dir)) return "无";
  return `art/${SRC_DIR}/${id}/（${existsSync(join(dir, PROMPT_FILE)) ? "有" : "无"} ${PROMPT_FILE}）`;
}

/** One row per resource ID found in the pack, the config, the maps, the registry or art/. */
export function buildCatalog(paths: CatalogPaths): CatalogRow[] {
  const manifestFile = join(paths.packDir, MANIFEST_FILE);
  if (!existsSync(manifestFile)) throw new Error("没有资源清单：先执行 make assets");
  const entries = new Map(readManifest(manifestFile).entries.map((e) => [e.id, e]));
  const refs = collectReferences(paths.root, paths.configDir, paths.mapsDir, paths.extrasFile);
  const nameOf = nameLookup(refs, loadTexts(paths.localesDir), parseResourceId);
  const art = scanFinalArt(paths.artDir);
  const skins = scanSkins(paths.packDir);
  const ids = [...new Set([...entries.keys(), ...refs.usedIn.keys(), ...art.keys()])].filter((id) => parseResourceId(id)).sort();
  return ids.map((id) => {
    const entry = entries.get(id);
    return {
      id,
      name: nameOf(id),
      category: categoryOf(parseResourceId(id)!),
      usedIn: (refs.usedIn.get(id) ?? []).join("; "),
      status: statusOf(entry),
      runtimeFile: entry ? [entry.file, ...(entry.frames ? [entry.frames] : [])].join("; ") : "",
      finalSource: (art.get(id) ?? ["无"]).join("; "),
      workDir: workDirOf(paths.artDir, id),
      license: entry?.license ?? "",
      skins: (skins.get(id) ?? []).join("; "),
    };
  });
}

function csvCell(text: string): string {
  return /[",;\r\n]/.test(text) ? `"${text.replace(/"/g, '""')}"` : text;
}

/** UTF-8 with BOM and CRLF, so Excel opens it with the Chinese intact. */
export function catalogCsv(rows: readonly CatalogRow[]): string {
  const lines = [HEADERS.map(([, h]) => h), ...rows.map((r) => HEADERS.map(([k]) => r[k]))];
  return `﻿${lines.map((cells) => cells.map(csvCell).join(",")).join("\r\n")}\r\n`;
}

/** 各状态的行数（make asset-catalog 的汇总行）。 */
export function statusCounts(rows: readonly CatalogRow[]): Map<string, number> {
  const counts = new Map<string, number>(Object.values(STATUS).map((s) => [s, 0]));
  for (const r of rows) counts.set(r.status, (counts.get(r.status) ?? 0) + 1);
  return counts;
}
