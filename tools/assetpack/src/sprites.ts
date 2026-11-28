import { basename } from "node:path";
import { type AnimationDef, type FrameRect, type LoopType, parseAnimation } from "./flare/animation.ts";
import type { ModStack } from "./modstack.ts";

/** How deep `INCLUDE` chains may go before we assume a loop. */
const MAX_INCLUDE_DEPTH = 4;

/** One action as the client plays it. */
export interface SpriteAction {
  /** Index into the sprite's `images`. */
  readonly image: number;
  readonly durationMs: number;
  readonly loop: LoopType;
  /** frames[frameIndex][direction] = x, y, w, h, anchor x, anchor y. */
  readonly frames: readonly (readonly FrameRect[])[];
}

/** A sprite as the client loads it: its sheets plus frame tables. */
export interface SpriteFile {
  /** WebP file names, relative to the sprite's own folder. */
  readonly images: readonly string[];
  readonly tint: readonly [number, number, number] | null;
  readonly actions: Readonly<Record<string, SpriteAction>>;
}

export interface ResolvedSprite {
  readonly file: SpriteFile;
  /** Mod-relative source image for each entry of `file.images`. */
  readonly sourceImages: readonly string[];
  /**
   * Name of the definition that brings the sheets: the sprite's own name,
   * or for a tinted variant the name of the sprite it reuses.
   */
  readonly owner: string;
}

export function webpName(sourceImage: string): string {
  return `${basename(sourceImage).replace(/\.[^.]+$/, "")}.webp`;
}

/** Builds the client form of a definition that brings its own sheets. */
function ownSprite(def: AnimationDef, owner: string): ResolvedSprite {
  const sheetNames = Object.keys(def.images);
  const sourceImages = sheetNames.map((name) => def.images[name] ?? "");
  const actions: Record<string, SpriteAction> = {};
  for (const [name, action] of Object.entries(def.actions)) {
    actions[name] = {
      image: sheetNames.indexOf(action.sheet),
      durationMs: action.durationMs,
      loop: action.loop,
      frames: action.frames,
    };
  }
  return { sourceImages, owner, file: { images: sourceImages.map(webpName), tint: def.tint, actions } };
}

/**
 * Reads an animation definition and follows its INCLUDE, if any, so the
 * result always carries images and a complete set of actions. A definition
 * without images of its own is a variant: it reuses everything from the
 * definition it includes and may add a tint.
 */
export async function resolveSprite(stack: ModStack, definition: string, depth = 0): Promise<ResolvedSprite> {
  if (depth > MAX_INCLUDE_DEPTH) {
    throw new Error(`${definition}: INCLUDE chain is too deep`);
  }
  const def = parseAnimation(await stack.read(definition), definition);
  const hasOwnImages = Object.keys(def.images).length > 0;

  let sprite: ResolvedSprite;
  if (hasOwnImages) {
    sprite = ownSprite(def, basename(definition).replace(/\.txt$/, ""));
  } else if (def.include) {
    const base = await resolveSprite(stack, def.include, depth + 1);
    sprite = { ...base, file: { ...base.file, tint: def.tint ?? base.file.tint } };
  } else {
    throw new Error(`${definition}: no image and nothing included`);
  }
  if (Object.keys(sprite.file.actions).length === 0) {
    throw new Error(`${definition}: no actions`);
  }
  return sprite;
}
