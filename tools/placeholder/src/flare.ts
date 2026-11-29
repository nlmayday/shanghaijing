import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";
import type { ManifestEntry } from "./manifest.ts";
import { parseResourceId } from "./resource-id.ts";

/**
 * Resource IDs for the Flare placeholder sprites that tools/assetpack
 * converts (docs/tasks/README.md §8). The object segment is FLARE plus the
 * Flare name without underscores; they are all placeholders under the
 * FLARE_EMPYREAN_CAMPAIGN license row.
 */
export const FLARE_LICENSE = "FLARE_EMPYREAN_CAMPAIGN";

interface FlareManifest {
  readonly tile?: { readonly width: number; readonly height: number };
  readonly heroes?: Readonly<Record<string, readonly string[]>>;
  readonly enemies?: readonly string[];
  readonly npcs?: readonly string[];
  readonly loot?: readonly string[];
  readonly tilesets?: readonly string[];
  readonly effects?: Readonly<Record<string, { readonly sprite: string }>>;
}

interface SpriteJson {
  readonly actions?: Readonly<Record<string, { readonly frames?: readonly (readonly (readonly number[])[])[] }>>;
}

function seg(name: string): string {
  return name.replace(/[^a-z0-9]/gi, "").toUpperCase();
}

export function flareEntries(flareDir: string, prefix: string): { entries: ManifestEntry[]; errors: string[] } {
  const m = JSON.parse(readFileSync(join(flareDir, "manifest.json"), "utf8")) as FlareManifest;
  const wanted: Array<{ id: string; path: string; type: "sprite" | "tileset" }> = [];
  for (const [gender, layers] of Object.entries(m.heroes ?? {})) {
    for (const layer of layers) wanted.push({ id: `CHR_FLARE${seg(gender)}_${seg(layer)}_SPRITE_V001`, path: `sprites/avatar/${gender}/${layer}.json`, type: "sprite" });
  }
  for (const name of m.enemies ?? []) wanted.push({ id: `MON_FLARE${seg(name)}_DEFAULT_SPRITE_V001`, path: `sprites/enemies/${name}.json`, type: "sprite" });
  for (const name of m.npcs ?? []) wanted.push({ id: `CHR_FLARE${seg(name)}_DEFAULT_SPRITE_V001`, path: `sprites/npcs/${name}.json`, type: "sprite" });
  for (const name of m.loot ?? []) wanted.push({ id: `EQP_FLARE${seg(name)}_LOOT_SPRITE_V001`, path: `sprites/loot/${name}.json`, type: "sprite" });
  const effects = new Set(Object.values(m.effects ?? {}).map((e) => e.sprite));
  for (const name of [...effects].sort()) wanted.push({ id: `VFX_FLARE${seg(name)}_DEFAULT_SPRITE_V001`, path: `sprites/effects/${name}.json`, type: "sprite" });
  for (const name of m.tilesets ?? []) wanted.push({ id: `ENV_FLARE${seg(name)}_DEFAULT_TILESET_V001`, path: `tilesets/${name}.json`, type: "tileset" });

  const entries: ManifestEntry[] = [];
  const errors: string[] = [];
  const seen = new Set<string>();
  for (const w of wanted) {
    if (!parseResourceId(w.id)) {
      errors.push(`Flare 素材 ${w.path} 得不到合法资源 ID：${w.id}`);
      continue;
    }
    if (seen.has(w.id)) {
      errors.push(`Flare 素材去掉下划线后重名：${w.id}`);
      continue;
    }
    seen.add(w.id);
    const full = join(flareDir, w.path);
    const size = w.type === "tileset" ? (m.tile ?? { width: 0, height: 0 }) : existsSync(full) ? frameSize(full) : { width: 0, height: 0 };
    entries.push({ id: w.id, type: w.type, file: `${prefix}/${w.path}`, width: size.width, height: size.height, placeholder: true, license: FLARE_LICENSE });
  }
  return { entries, errors };
}

/** Largest frame of a converted sprite: frames are [x, y, w, h, originX, originY]. */
export function frameSize(file: string): { width: number; height: number } {
  const sprite = JSON.parse(readFileSync(file, "utf8")) as SpriteJson;
  let width = 0;
  let height = 0;
  for (const action of Object.values(sprite.actions ?? {})) {
    for (const direction of action.frames ?? []) {
      for (const f of direction) {
        width = Math.max(width, f[2] ?? 0);
        height = Math.max(height, f[3] ?? 0);
      }
    }
  }
  return { width, height };
}
