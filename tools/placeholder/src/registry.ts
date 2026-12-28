import { existsSync, readFileSync, readdirSync, statSync } from "node:fs";
import { join } from "node:path";
import { parse as parseYaml } from "yaml";
import { isResourceId } from "./resource-id.ts";
import { type SpriteAlias, parseSpriteAliases } from "./sprite-alias.ts";

/**
 * The resource registry: every resource ID the configuration refers to.
 * Once the formal data is in (P0-D08–D10) the IDs come from data/config;
 * until then from a fixture list.
 */
export interface RegistryOptions {
  readonly configDir: string;
  /** YAML with `ids: [...]`, used when the config holds no resource ID. */
  readonly fixture?: string;
  /** data/maps: map sources whose resource IDs (marker art_id) are collected too. */
  readonly mapsDir?: string;
}

export function collectRegistry(options: RegistryOptions): string[] {
  const found = new Set<string>();
  if (existsSync(options.configDir)) {
    for (const file of yamlFiles(options.configDir)) collectIds(parseYaml(readFileSync(file, "utf8")), found);
  }
  const fromConfig = found.size;
  if (options.mapsDir && existsSync(options.mapsDir)) {
    for (const file of yamlFiles(options.mapsDir)) collectIds(parseYaml(readFileSync(file, "utf8")), found);
  }
  if (fromConfig === 0 && options.fixture) {
    const doc = parseYaml(readFileSync(options.fixture, "utf8")) as { ids?: unknown };
    if (!Array.isArray(doc.ids)) throw new Error(`${options.fixture}: 缺 ids 列表`);
    for (const id of doc.ids) {
      if (typeof id !== "string" || !isResourceId(id)) throw new Error(`${options.fixture}: 不是合法资源 ID：${String(id)}`);
      found.add(id);
    }
  }
  return [...found].sort();
}

/** A resource ID of ours drawn from a converted Flare sprite while it is a placeholder (docs/tasks/README.md §8). */
export interface FlareAlias {
  readonly id: string;
  /** Sprite JSON path inside the Flare pack, e.g. `sprites/enemies/goblin.json`. */
  readonly path: string;
  /** ASSET_LICENSES.csv row of the Flare sprite: the ID's own row unless the registry names another (an ID whose own row is final art). */
  readonly license: string;
}

export interface Extras {
  readonly ids: string[];
  readonly aliases: FlareAlias[];
  /** Derived sprite IDs that show another ID's art (docs/architecture/assets.md §7). */
  readonly spriteAliases: SpriteAlias[];
}

/** Resources no config row refers to yet (HUD art, the dummy, the player sprite) and the Flare mapping of sprites. */
export function loadExtras(file: string): Extras {
  if (!existsSync(file)) return { ids: [], aliases: [], spriteAliases: [] };
  const doc = (parseYaml(readFileSync(file, "utf8")) ?? {}) as { ids?: unknown; flare_sprites?: unknown; sprite_aliases?: unknown };
  const ids = new Set<string>();
  const check = (id: unknown): string => {
    if (typeof id !== "string" || !isResourceId(id)) throw new Error(`${file}: 不是合法资源 ID：${String(id)}`);
    return id;
  };
  if (doc.ids !== undefined) {
    if (!Array.isArray(doc.ids)) throw new Error(`${file}: ids 必须是列表`);
    for (const id of doc.ids) ids.add(check(id));
  }
  const aliases: FlareAlias[] = [];
  const map = doc.flare_sprites;
  if (map !== undefined) {
    if (typeof map !== "object" || map === null || Array.isArray(map)) throw new Error(`${file}: flare_sprites 必须是 ID 到路径的映射`);
    for (const [id, value] of Object.entries(map)) {
      aliases.push(flareAlias(file, check(id), value));
      ids.add(id);
    }
  }
  const spriteAliases = parseSpriteAliases(doc.sprite_aliases, file);
  for (const a of spriteAliases) ids.add(a.id);
  return { ids: [...ids].sort(), aliases, spriteAliases };
}

/** A flare_sprites value: a path (licence = the ID's own row) or { path, license }. */
function flareAlias(file: string, id: string, value: unknown): FlareAlias {
  const obj = typeof value === "object" && value !== null && !Array.isArray(value) ? (value as Record<string, unknown>) : null;
  const path = obj ? obj["path"] : value;
  const license = obj ? obj["license"] : id;
  if (typeof path !== "string" || !path.startsWith("sprites/") || !path.endsWith(".json")) {
    throw new Error(`${file}: ${id} 的 Flare 路径应为 sprites/<组>/<名>.json`);
  }
  if (typeof license !== "string" || license === "") throw new Error(`${file}: ${id} 的 license 必须是 ASSET_LICENSES.csv 的一行`);
  return { id, path, license };
}

function yamlFiles(dir: string): string[] {
  const out: string[] = [];
  for (const name of readdirSync(dir).sort()) {
    if (name.startsWith(".")) continue;
    const path = join(dir, name);
    if (statSync(path).isDirectory()) out.push(...yamlFiles(path));
    else if (name.endsWith(".yaml") || name.endsWith(".yml")) out.push(path);
  }
  return out;
}

function collectIds(node: unknown, into: Set<string>): void {
  if (typeof node === "string") {
    if (isResourceId(node)) into.add(node);
  } else if (Array.isArray(node)) {
    for (const v of node) collectIds(v, into);
  } else if (node && typeof node === "object") {
    for (const v of Object.values(node)) collectIds(v, into);
  }
}

/**
 * Resource IDs the map sources refer to: marker art_id, and any other field
 * holding one (the props list's art_id / corner_art_id when a map has it).
 */
export function collectMapResourceIds(mapsDir: string): Set<string> {
  const found = new Set<string>();
  if (!existsSync(mapsDir)) return found;
  for (const file of yamlFiles(mapsDir)) collectIds(parseYaml(readFileSync(file, "utf8")), found);
  return found;
}
