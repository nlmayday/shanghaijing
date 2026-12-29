import { existsSync, readFileSync, readdirSync, statSync } from "node:fs";
import { join } from "node:path";
import { validateFrameTable } from "./atlas.ts";
import { parseResourceId } from "./resource-id.ts";
import { pngSize } from "./webp.ts";

/**
 * Final art in art/ (docs/architecture/assets.md §3): art/<类别>/<资源ID>.png,
 * and for sequence frames art/sprites/<资源ID>.png plus <资源ID>.json.
 * Folders starting with "_" or "." are never scanned.
 */

/** The category folder whose images are sequence-frame atlases with frame tables. */
export const SPRITES_CATEGORY = "sprites";

export interface ArtSource {
  readonly id: string;
  /** Absolute path of the PNG. */
  readonly png: string;
  /** Absolute path of the frame table; only atlases have one. */
  readonly frames?: string;
}

export interface ArtScan {
  readonly found: ReadonlyMap<string, ArtSource>;
  readonly warnings: readonly string[];
}

/**
 * A sprite sheet without a frame table is never final art: the client would
 * read it as a Flare sprite and draw it wrong. It is skipped with a warning
 * (not an error, so a half-moved drop does not stop everyone's make assets);
 * the ID keeps its Flare alias or placeholder.
 */
export function scanArt(artDir: string): ArtScan {
  const found = new Map<string, ArtSource>();
  const warnings: string[] = [];
  if (!existsSync(artDir)) return { found, warnings };
  for (const category of readdirSync(artDir).sort()) {
    const dir = join(artDir, category);
    if (category.startsWith("_") || category.startsWith(".") || !statSync(dir).isDirectory()) continue;
    for (const name of readdirSync(dir).sort()) {
      const id = name.endsWith(".png") ? name.slice(0, -4) : "";
      const parsed = parseResourceId(id);
      if (!parsed) continue;
      const png = join(dir, name);
      const frames = join(dir, `${id}.json`);
      if (category === SPRITES_CATEGORY && existsSync(frames)) {
        found.set(id, { id, png, frames });
      } else if (category === SPRITES_CATEGORY || parsed.assetType === "SPRITE") {
        warnings.push(`跳过没有帧表的序列帧图 ${id}（${png}）：序列帧要放在 art/${SPRITES_CATEGORY}/ 并带同名 .json 帧表，否则不当正式图`);
      } else {
        found.set(id, { id, png });
      }
    }
  }
  return { found, warnings };
}

/** Reads and validates an atlas source's frame table against its image. */
/** `toDisplay`：这张图集打包时缩到显示尺寸（纹理上限按缩后的尺寸查）。 */
export function loadFrameTable(source: ArtSource, toDisplay = false): { table: Record<string, unknown> | null; errors: string[] } {
  if (!source.frames) return { table: null, errors: [] };
  let raw: unknown;
  try {
    raw = JSON.parse(readFileSync(source.frames, "utf8"));
  } catch (error) {
    return { table: null, errors: [`帧表 ${source.id}：读不出 JSON（${error instanceof Error ? error.message : String(error)}）`] };
  }
  let size: { width: number; height: number };
  try {
    size = pngSize(readFileSync(source.png));
  } catch (error) {
    return { table: null, errors: [`图集 ${source.id}：${error instanceof Error ? error.message : String(error)}`] };
  }
  const packScale = toDisplay && typeof (raw as Record<string, unknown> | null)?.scale === "number" ? Math.min(1, (raw as Record<string, number>).scale!) : 1;
  const errors = validateFrameTable(raw, source.id, size, packScale);
  return errors.length > 0 ? { table: null, errors } : { table: raw as Record<string, unknown>, errors };
}
