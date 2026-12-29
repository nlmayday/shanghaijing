import { ATLAS_TYPE, packAtlas } from "./atlas.ts";
import { applyCellTint } from "./cell-tint.ts";
import { pruneStale, writeHashed } from "./hashname.ts";
import { CATEGORY_SPECS, type ResourceId } from "./resource-id.ts";
import { type PipelineConfig, pngSize, profileFor, scalesToDisplay, toWebp } from "./webp.ts";

/** One packed resource: what a manifest entry needs besides id, placeholder and licence. */
export interface Packed {
  readonly type: string;
  /** Pack-relative paths. */
  readonly file: string;
  readonly frames?: string;
  readonly width: number;
  readonly height: number;
}

export interface PackInput {
  readonly id: ResourceId;
  readonly outDir: string;
  /** Pack-relative folder, e.g. "" for the base pack or "skins/xue/" for a skin. */
  readonly prefix: string;
  readonly png: Buffer;
  /** The validated frame table of an atlas; null for a single image. */
  readonly table: Record<string, unknown> | null;
  readonly pipeline: PipelineConfig;
  readonly cwebp?: string | undefined;
  /** The base pack's final art from art/: only it gets the pipeline's cell_tints (never placeholders or skins). */
  readonly finalArt?: boolean;
}

/**
 * Writes one resource under a content-hashed name and removes its earlier
 * builds: an atlas as lossless WebP plus its frame table, a single image as
 * WebP by its asset type's profile (or PNG when keep_png names it), after any
 * cell_tints adjustment for its ID.
 */
export function packResource(input: PackInput): Packed {
  const spec = CATEGORY_SPECS[input.id.assetType];
  const stem = `${input.prefix}${spec.kind}s/${input.id.id}`;
  if (input.table) {
    const profile = input.pipeline.spriteAtlas;
    if (!profile) throw new Error("素材管线配置没有 sprite_atlas：打不了序列帧图集");
    return { type: ATLAS_TYPE, ...packAtlas(input.outDir, stem, input.png, input.table, profile, input.cwebp, scalesToDisplay(input.pipeline, input.id.id)) };
  }
  if (input.pipeline.keepPng.some((e) => e.id === input.id.id)) {
    const file = writeHashed(input.outDir, stem, "png", input.png);
    pruneStale(input.outDir, stem, [file]);
    return { type: spec.kind, file, ...pngSize(input.png) };
  }
  const tint = input.finalArt ? input.pipeline.cellTints.find((t) => t.id === input.id.id) : undefined;
  const png = tint ? applyCellTint(input.png, tint) : input.png;
  const image = toWebp(png, profileFor(input.pipeline, input.id.assetType), input.cwebp);
  const file = writeHashed(input.outDir, stem, "webp", image.data);
  pruneStale(input.outDir, stem, [file]);
  return { type: spec.kind, file, width: image.width, height: image.height };
}
