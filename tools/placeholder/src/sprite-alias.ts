import type { ManifestEntry } from "./manifest.ts";
import { isResourceId } from "./resource-id.ts";

/**
 * Sprite aliases (docs/architecture/assets.md §7): a derived resource ID
 * (a weakened or recoloured variant whose ID follows from its template ID)
 * shows the art of a source ID. The manifest gets an entry for the derived ID
 * that points at the source's file and frame table; no file is copied.
 */
export interface SpriteAlias {
  /** The derived ID, as the config and the client compute it. */
  readonly id: string;
  /** The ID whose art it shows. */
  readonly source: string;
}

/** Parses the `sprite_aliases` mapping (derived → source) of data/assets/registry.yaml. */
export function parseSpriteAliases(node: unknown, file: string): SpriteAlias[] {
  if (node === undefined || node === null) return [];
  if (typeof node !== "object" || Array.isArray(node)) throw new Error(`${file}: sprite_aliases 必须是派生 ID 到源 ID 的映射`);
  return Object.entries(node).map(([id, source]) => {
    if (!isResourceId(id)) throw new Error(`${file}: sprite_aliases 里不是合法资源 ID：${id}`);
    if (typeof source !== "string" || !isResourceId(source)) throw new Error(`${file}: ${id} 的源不是合法资源 ID：${String(source)}`);
    if (source === id) throw new Error(`${file}: ${id} 的别名指向自己`);
    return { id, source };
  });
}

export interface AliasResult {
  readonly entries: ManifestEntry[];
  readonly errors: string[];
}

/**
 * Adds the derived entries after every real entry exists. Errors: the source
 * is not in the manifest, the source is itself a derived ID (chain), the
 * derived ID is also a real asset (`realIds`: IDs with final art or a Flare
 * mapping) or already has an entry.
 */
export function applySpriteAliases(entries: readonly ManifestEntry[], aliases: readonly SpriteAlias[], realIds: ReadonlySet<string>): AliasResult {
  const errors: string[] = [];
  const derivedIds = new Set(aliases.map((a) => a.id));
  const byId = new Map(entries.map((e) => [e.id, e]));
  const added: ManifestEntry[] = [];
  for (const alias of aliases) {
    if (realIds.has(alias.id)) {
      errors.push(`精灵别名 ${alias.id}：它同时是真实资源（有自己的美术图或 Flare 映射），别名与真实资源冲突`);
      continue;
    }
    if (derivedIds.has(alias.source)) {
      errors.push(`精灵别名 ${alias.id} → ${alias.source}：源本身也是别名，不允许链式别名`);
      continue;
    }
    const source = byId.get(alias.source);
    if (!source) {
      errors.push(`精灵别名 ${alias.id}：源 ${alias.source} 不在资源清单里`);
      continue;
    }
    added.push({ ...source, id: alias.id });
  }
  return { entries: [...entries, ...added], errors };
}
