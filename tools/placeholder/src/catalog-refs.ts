import { existsSync, readFileSync, readdirSync, statSync } from "node:fs";
import { join, relative, sep } from "node:path";
import { parse as parseYaml } from "yaml";
import { type ResourceId, isResourceId } from "./resource-id.ts";

/**
 * 资源总表的引用与中文名（docs/architecture/assets.md §8）：哪些配置行、地图点位、
 * 资源清单增量引用了一个资源 ID，以及经配置行的 display_name_key / name_key 查到的中文。
 */

export interface References {
  /** 资源 ID → 用在哪（按配置、地图、资源清单增量的顺序，去重）。 */
  readonly usedIn: ReadonlyMap<string, readonly string[]>;
  /** 资源 ID → 引用它的配置行的文案键（第一处）。 */
  readonly nameKeys: ReadonlyMap<string, string>;
}

interface Context {
  readonly rowId?: string;
  readonly nameKey?: string;
}

const NAME_FIELDS = ["display_name_key", "name_key"] as const;

const posix = (path: string): string => path.split(sep).join("/");

function add(map: Map<string, string[]>, id: string, where: string): void {
  const list = map.get(id) ?? [];
  if (!list.includes(where)) map.set(id, [...list, where]);
}

/** Visits every resource ID string with the nearest enclosing row id and name key. */
function walk(node: unknown, ctx: Context, visit: (id: string, ctx: Context) => void): void {
  if (typeof node === "string") {
    if (isResourceId(node)) visit(node, ctx);
  } else if (Array.isArray(node)) {
    for (const v of node) walk(v, ctx, visit);
  } else if (node && typeof node === "object") {
    const obj = node as Record<string, unknown>;
    const rowId = typeof obj["id"] === "string" ? obj["id"] : ctx.rowId;
    const nameKey = NAME_FIELDS.map((f) => obj[f]).find((v): v is string => typeof v === "string") ?? ctx.nameKey;
    const next: Context = { ...(rowId === undefined ? {} : { rowId }), ...(nameKey === undefined ? {} : { nameKey }) };
    for (const v of Object.values(obj)) walk(v, next, visit);
  }
}

export function yamlFiles(dir: string): string[] {
  if (!existsSync(dir)) return [];
  const out: string[] = [];
  for (const name of readdirSync(dir).sort()) {
    if (name.startsWith(".")) continue;
    const path = join(dir, name);
    if (statSync(path).isDirectory()) out.push(...yamlFiles(path));
    else if (name.endsWith(".yaml") || name.endsWith(".yml")) out.push(path);
  }
  return out;
}

const readYaml = (file: string): unknown => parseYaml(readFileSync(file, "utf8"));

/** data/config: "<相对 data/config 的文件> <行 id>"；data/maps: "地图 <地图目录> <点位 id>"；registry: "<文件> ids|flare_sprites"。 */
export function collectReferences(root: string, configDir: string, mapsDir: string, extrasFile: string): References {
  const usedIn = new Map<string, string[]>();
  const nameKeys = new Map<string, string>();
  for (const file of yamlFiles(configDir)) {
    const rel = posix(relative(configDir, file));
    walk(readYaml(file), {}, (id, ctx) => {
      add(usedIn, id, ctx.rowId ? `${rel} ${ctx.rowId}` : rel);
      if (ctx.nameKey && !nameKeys.has(id)) nameKeys.set(id, ctx.nameKey);
    });
  }
  for (const file of yamlFiles(mapsDir)) {
    const map = posix(relative(mapsDir, file)).split("/")[0]!.replace(/\.ya?ml$/, "");
    walk(readYaml(file), {}, (id, ctx) => add(usedIn, id, ctx.rowId && ctx.rowId !== map ? `地图 ${map} ${ctx.rowId}` : `地图 ${map}`));
  }
  if (existsSync(extrasFile)) {
    const rel = posix(relative(root, extrasFile));
    const doc = (readYaml(extrasFile) ?? {}) as Record<string, unknown>;
    for (const section of ["ids", "flare_sprites"]) {
      const value = doc[section];
      const ids = Array.isArray(value) ? value : value && typeof value === "object" ? Object.keys(value) : [];
      for (const id of ids) if (typeof id === "string" && isResourceId(id)) add(usedIn, id, `${rel} ${section}`);
    }
  }
  return { usedIn, nameKeys };
}

const LOC_LINE = /^\s*"(loc\.[^"]+)"\s*:\s*"((?:[^"\\]|\\.)*)"/gm;

/** 文案表 web/src/i18n/locales/zh-CN*.ts 的 "键": "中文" 行。 */
export function loadTexts(localesDir: string): Map<string, string> {
  const texts = new Map<string, string>();
  if (!existsSync(localesDir)) return texts;
  for (const name of readdirSync(localesDir).sort()) {
    if (!/^zh-CN.*\.ts$/.test(name) || name.includes(".test.")) continue;
    for (const m of readFileSync(join(localesDir, name), "utf8").matchAll(LOC_LINE)) {
      if (!texts.has(m[1]!)) texts.set(m[1]!, JSON.parse(`"${m[2]!}"`) as string);
    }
  }
  return texts;
}

const objectKey = (id: ResourceId): string => `${id.domain}_${id.object}`;
const norm = (text: string): string => text.replace(/[^a-z0-9]/gi, "").toUpperCase();

/** Values seen once per key; keys seen with two different values are dropped (not reliably derivable). */
function unique(pairs: ReadonlyArray<readonly [string, string]>): Map<string, string> {
  const out = new Map<string, string>();
  const clash = new Set<string>();
  for (const [k, v] of pairs) {
    if (out.has(k) && out.get(k) !== v) clash.add(k);
    else out.set(k, v);
  }
  for (const k of clash) out.delete(k);
  return out;
}

/**
 * 中文名查找，按可靠程度：
 * 1. 配置行直接引用这个 ID → 行的文案键；
 * 2. 同域同对象（例如 MON_M101 的立绘与序列帧）的已知文案键，只在唯一时用；
 * 3. 怪物与 NPC 的对象段对上文案键 loc.monster.<模板>.name / loc.npc.<编号>.name（去掉非字母数字后比较），只在唯一时用。
 */
export function nameLookup(refs: References, texts: ReadonlyMap<string, string>, parse: (id: string) => ResourceId | null): (id: string) => string {
  const byObject = unique([...refs.nameKeys].flatMap(([id, key]) => {
    const p = parse(id);
    return p && !GENERIC_OBJECTS.has(p.object) ? [[objectKey(p), key] as const] : [];
  }));
  const byLoc = unique([...texts.keys()].flatMap((key) => {
    const m = /^loc\.(monster|npc)\.([^.]+)\.name$/.exec(key);
    return m ? [[`${m[1]}:${norm(m[2]!)}`, key] as const] : [];
  }));
  return (id) => {
    const p = parse(id);
    const key = refs.nameKeys.get(id) ?? (p ? (byObject.get(objectKey(p)) ?? byLoc.get(locKey(p))) : undefined);
    return key ? (texts.get(key) ?? "") : "";
  };
}

/** Object segments shared by many things (CHR_NPC_<编号>_BUST): never a name on their own. */
const GENERIC_OBJECTS = new Set(["NPC"]);

function locKey(p: ResourceId): string {
  if (p.domain === "MON") return `monster:${p.object}`;
  if (p.domain === "CHR" && p.object === "NPC") return `npc:${p.variant}`;
  if (p.domain === "CHR" && p.object.startsWith("NPC")) return `npc:${p.object.slice(3)}`;
  return "";
}
