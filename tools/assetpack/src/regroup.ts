import type { FrameRect } from "./flare/animation.ts";
import type { SpriteAction, SpriteFile } from "./sprites.ts";

/**
 * Which actions share a sheet. A Flare sheet holds every action of a
 * creature, but a creature on screen mostly stands and walks: those come
 * first, alone, so seeing a monster downloads only what it shows. The
 * rest follow in groups that tend to be needed together.
 */
export const ACTION_GROUPS: readonly (readonly [string, readonly string[]])[] = [
  ["move", ["stance", "run", "run_alt", "spawn"]],
  ["swing", ["swing"]],
  ["hit", ["hit", "die", "critdie"]],
  ["cast", ["cast", "shoot", "block"]],
];
const OTHER_GROUP = "other";
/** Transparent pixels between pieces, so smoothing never pulls in a neighbour. */
const GAP = 2;
/**
 * Bump when the way sheets are laid out changes (the gap, the packing
 * order, the shelf algorithm): every cut sheet is then made again, even
 * where its frame table happens to come out the same.
 */
export const LAYOUT_VERSION = 1;

/** A rectangle copied from a source sheet into a new one. */
export interface Piece {
  /** Index into the original sprite's images. */
  readonly source: number;
  readonly sx: number;
  readonly sy: number;
  readonly width: number;
  readonly height: number;
  readonly dx: number;
  readonly dy: number;
}

/** One new sheet: its file name, size and what goes where. */
export interface SheetPlan {
  readonly name: string;
  readonly width: number;
  readonly height: number;
  readonly pieces: readonly Piece[];
}

export interface Regrouped {
  /** The sprite with its actions pointing at the new sheets. */
  readonly file: SpriteFile;
  readonly sheets: readonly SheetPlan[];
}

function groupOf(action: string): string {
  return ACTION_GROUPS.find(([, actions]) => actions.includes(action))?.[0] ?? OTHER_GROUP;
}

/** Action names by group, groups in the fixed order and the leftovers last. */
function groupActions(actions: readonly string[]): [string, string[]][] {
  const order = [...ACTION_GROUPS.map(([name]) => name), OTHER_GROUP];
  const byGroup = new Map<string, string[]>();
  for (const name of actions) {
    const group = groupOf(name);
    byGroup.set(group, [...(byGroup.get(group) ?? []), name]);
  }
  return order.filter((group) => byGroup.has(group)).map((group) => [group, byGroup.get(group) ?? []]);
}

interface Wanted {
  readonly key: string;
  readonly source: number;
  readonly sx: number;
  readonly sy: number;
  readonly width: number;
  readonly height: number;
}

function rectKey(source: number, rect: FrameRect): string {
  return `${source}:${rect[0]},${rect[1]},${rect[2]},${rect[3]}`;
}

/** The distinct, non-empty rectangles the actions show. */
function wantedPieces(sprite: SpriteFile, actions: readonly string[]): Wanted[] {
  const seen = new Map<string, Wanted>();
  for (const name of actions) {
    const action = sprite.actions[name];
    if (!action) continue;
    for (const row of action.frames) {
      for (const rect of row) {
        if (rect[2] <= 0 || rect[3] <= 0) continue;
        const key = rectKey(action.image, rect);
        if (!seen.has(key)) seen.set(key, { key, source: action.image, sx: rect[0], sy: rect[1], width: rect[2], height: rect[3] });
      }
    }
  }
  return [...seen.values()];
}

/**
 * Orders strings by UTF-16 code units: the same on every machine, unlike
 * localeCompare, whose order follows the host's locale data. Output that
 * is content-hashed must not depend on where it was built.
 */
export function byCodeUnits(a: string, b: string): number {
  return a < b ? -1 : a > b ? 1 : 0;
}

/**
 * Places pieces in rows, tallest first, in a sheet about as wide as it is
 * tall; null when they do not fit within maxSide either way.
 */
function shelfPack(pieces: readonly Wanted[], maxSide: number): { width: number; height: number; at: Map<string, [number, number]> } | null {
  if (pieces.some((p) => p.width > maxSide || p.height > maxSide)) return null;
  const area = pieces.reduce((sum, p) => sum + (p.width + GAP) * (p.height + GAP), 0);
  const widest = Math.max(...pieces.map((p) => p.width));
  const sorted = [...pieces].sort((a, b) => b.height - a.height || b.width - a.width || byCodeUnits(a.key, b.key));
  for (const width of [Math.min(maxSide, Math.max(widest, Math.ceil(Math.sqrt(area)))), maxSide]) {
    const at = new Map<string, [number, number]>();
    let x = 0;
    let y = 0;
    let rowHeight = 0;
    let usedWidth = 0;
    for (const piece of sorted) {
      if (x > 0 && x + piece.width > width) {
        y += rowHeight + GAP;
        x = 0;
        rowHeight = 0;
      }
      at.set(piece.key, [x, y]);
      usedWidth = Math.max(usedWidth, x + piece.width);
      x += piece.width + GAP;
      rowHeight = Math.max(rowHeight, piece.height);
    }
    const height = y + rowHeight;
    if (height <= maxSide) return { width: Math.max(usedWidth, 1), height: Math.max(height, 1), at };
  }
  return null;
}

/** Points each frame of an action at where its piece now lies. */
function moved(action: SpriteAction, image: number, at: Map<string, [number, number]>): SpriteAction {
  return {
    ...action,
    image,
    frames: action.frames.map((row) =>
      row.map((rect): FrameRect => {
        const place = at.get(rectKey(action.image, rect));
        if (rect[2] <= 0 || rect[3] <= 0 || !place) return [0, 0, rect[2], rect[3], rect[4], rect[5]];
        return [place[0], place[1], rect[2], rect[3], rect[4], rect[5]];
      }),
    ),
  };
}

/**
 * Splits a sprite's sheets by action group: each group gets a sheet of
 * its own, cut from the originals, with the frame tables pointed at it.
 * A group too big for one sheet of maxSide pixels gets a sheet per
 * action; an action too big even then cannot be packed.
 */
export function regroup(sprite: SpriteFile, base: string, maxSide: number): Regrouped {
  const sheets: SheetPlan[] = [];
  const actions: Record<string, SpriteAction> = {};
  const emit = (name: string, members: readonly string[]): boolean => {
    const pieces = wantedPieces(sprite, members);
    if (pieces.length === 0) {
      for (const member of members) {
        const action = sprite.actions[member];
        if (action) actions[member] = moved(action, 0, new Map());
      }
      return true;
    }
    const packed = shelfPack(pieces, maxSide);
    if (!packed) return false;
    const image = sheets.length;
    sheets.push({
      name: `${name}.webp`,
      width: packed.width,
      height: packed.height,
      pieces: pieces.map((p) => {
        const [dx, dy] = packed.at.get(p.key) ?? [0, 0];
        return { source: p.source, sx: p.sx, sy: p.sy, width: p.width, height: p.height, dx, dy };
      }),
    });
    for (const member of members) {
      const action = sprite.actions[member];
      if (action) actions[member] = moved(action, image, packed.at);
    }
    return true;
  };

  for (const [group, members] of groupActions(Object.keys(sprite.actions))) {
    if (emit(`${base}_${group}`, members)) continue;
    for (const member of members) {
      if (!emit(`${base}_${group}_${member}`, [member])) {
        throw new Error(`${base}: action ${member} does not fit in a ${maxSide}x${maxSide} sheet`);
      }
    }
  }
  // An action with nothing to draw points at image 0; a sprite with no sheet at all keeps none.
  const ordered: Record<string, SpriteAction> = {};
  for (const name of Object.keys(sprite.actions)) {
    const action = actions[name];
    if (action) ordered[name] = action;
  }
  return { file: { images: sheets.map((s) => s.name), tint: sprite.tint, actions: ordered }, sheets };
}
