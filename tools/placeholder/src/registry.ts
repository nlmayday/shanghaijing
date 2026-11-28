import { existsSync, readFileSync, readdirSync, statSync } from "node:fs";
import { join } from "node:path";
import { parse as parseYaml } from "yaml";
import { isResourceId } from "./resource-id.ts";

/**
 * The resource registry: every resource ID the configuration refers to.
 * Once the formal data is in (P0-D08–D10) the IDs come from data/config;
 * until then from a fixture list.
 */
export interface RegistryOptions {
  readonly configDir: string;
  /** YAML with `ids: [...]`, used when the config holds no resource ID. */
  readonly fixture?: string;
}

export function collectRegistry(options: RegistryOptions): string[] {
  const found = new Set<string>();
  if (existsSync(options.configDir)) {
    for (const file of yamlFiles(options.configDir)) collectIds(parseYaml(readFileSync(file, "utf8")), found);
  }
  if (found.size === 0 && options.fixture) {
    const doc = parseYaml(readFileSync(options.fixture, "utf8")) as { ids?: unknown };
    if (!Array.isArray(doc.ids)) throw new Error(`${options.fixture}: 缺 ids 列表`);
    for (const id of doc.ids) {
      if (typeof id !== "string" || !isResourceId(id)) throw new Error(`${options.fixture}: 不是合法资源 ID：${String(id)}`);
      found.add(id);
    }
  }
  return [...found].sort();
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
