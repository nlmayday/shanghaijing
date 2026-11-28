import type { FrameRect } from "./animation.ts";
import { parseDuration } from "./animation.ts";
import { type DefLine, defError, keyValue, meaningfulLines, parseIntegers } from "./lines.ts";

/** One frame of an animated tile: where it sits in the image and for how long. */
export interface TileFrame {
  readonly x: number;
  readonly y: number;
  readonly durationMs: number;
}

/** One `[tileset]` section: an image and the tiles cut from it. */
export interface TilesetDef {
  readonly image: string;
  /** Tile id -> rectangle and anchor. Ids are unique across the whole file. */
  readonly tiles: Readonly<Record<number, FrameRect>>;
  readonly animations: Readonly<Record<number, readonly TileFrame[]>>;
}

interface TilesetDraft {
  image: string | null;
  readonly tiles: Record<number, FrameRect>;
  readonly animations: Record<number, TileFrame[]>;
}

function parseTile(file: string, line: DefLine, value: string): readonly [number, FrameRect] {
  const numbers = parseIntegers(value);
  if (!numbers || numbers.length !== 7 || numbers.slice(0, 5).some((n) => n < 0)) {
    throw defError(file, line, "tile needs id, x, y, w, h, ox, oy as whole numbers");
  }
  const [id = 0, x = 0, y = 0, w = 0, h = 0, ox = 0, oy = 0] = numbers;
  return [id, [x, y, w, h, ox, oy]];
}

/** Parses `id;x,y,duration;x,y,duration;`. */
function parseTileAnimation(file: string, line: DefLine, value: string): readonly [number, TileFrame[]] {
  const [idText = "", ...steps] = value.split(";").map((part) => part.trim());
  const frames = steps.filter((step) => step !== "").map((step) => {
    const [x, y, duration] = step.split(",").map((part) => part.trim());
    if (!x || !y || !duration || !/^\d+$/.test(x) || !/^\d+$/.test(y)) {
      throw defError(file, line, "animation steps must be x,y,duration");
    }
    try {
      return { x: Number(x), y: Number(y), durationMs: parseDuration(duration) };
    } catch {
      throw defError(file, line, "animation step has an unsupported duration");
    }
  });
  if (!/^\d+$/.test(idText) || frames.length === 0) {
    throw defError(file, line, "animation needs a tile id and at least one step");
  }
  return [Number(idText), frames];
}

/** Parses a Flare tileset definition file into its sections. */
export function parseTilesets(source: string, file: string): TilesetDef[] {
  const drafts: TilesetDraft[] = [];
  const seen = new Set<number>();

  for (const line of meaningfulLines(source)) {
    if (line.text === "[tileset]") {
      drafts.push({ image: null, tiles: {}, animations: {} });
      continue;
    }
    const pair = keyValue(line.text);
    if (!pair) continue;
    const [key, value] = pair;
    const draft = drafts.at(-1);
    if (!draft) {
      throw defError(file, line, `${key} outside of a [tileset] section`);
    }
    if (key === "img") {
      draft.image = value;
    } else if (key === "tile") {
      if (draft.image === null) throw defError(file, line, "tile before the section's img");
      const [id, rect] = parseTile(file, line, value);
      if (seen.has(id)) throw defError(file, line, `duplicate tile id ${id}`);
      seen.add(id);
      draft.tiles[id] = rect;
    } else if (key === "animation") {
      const [id, frames] = parseTileAnimation(file, line, value);
      draft.animations[id] = frames;
    }
  }

  return drafts
    .filter((draft): draft is TilesetDraft & { image: string } => draft.image !== null)
    .map((draft) => ({ image: draft.image, tiles: draft.tiles, animations: draft.animations }));
}
