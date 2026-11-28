import { defError, keyValue, meaningfulLines } from "./lines.ts";

/**
 * Sprite sheet row for each direction name Flare uses. Flare names a row
 * by the map direction the sprite faces, and row 0 is map south-west. The
 * isometric map is turned 45 degrees on screen, so that row looks west.
 */
export const DIRECTION_INDEX = { SW: 0, W: 1, NW: 2, N: 3, NE: 4, E: 5, SE: 6, S: 7 } as const;

export type Compass = keyof typeof DIRECTION_INDEX;

/** The body slots a character is drawn from. */
export const SLOTS = ["main", "off", "feet", "legs", "hands", "chest", "head"] as const;

export type Slot = (typeof SLOTS)[number];

const DIRECTION_COUNT = 8;

function isCompass(value: string): value is Compass {
  return Object.hasOwn(DIRECTION_INDEX, value);
}

function isSlot(value: string): value is Slot {
  return (SLOTS as readonly string[]).includes(value);
}

/**
 * Parses hero_layers.txt: for each facing, the order in which body slots
 * are drawn (first is furthest back). The result is indexed by sprite sheet row.
 */
export function parseHeroLayers(source: string, file: string): Slot[][] {
  const order: (Slot[] | undefined)[] = new Array<Slot[] | undefined>(DIRECTION_COUNT).fill(undefined);
  for (const line of meaningfulLines(source)) {
    const pair = keyValue(line.text);
    if (!pair || pair[0] !== "layer") continue;
    const [direction = "", ...slots] = pair[1].split(",").map((part) => part.trim());
    if (!isCompass(direction)) {
      throw defError(file, line, `unknown direction "${direction}"`);
    }
    if (!slots.every(isSlot)) {
      throw defError(file, line, "unknown body slot");
    }
    const index = DIRECTION_INDEX[direction];
    if (order[index]) {
      throw defError(file, line, `direction ${direction} is listed twice`);
    }
    order[index] = slots;
  }
  return order.map((slots, index) => {
    if (!slots) {
      throw new Error(`${file}: layer order is missing for direction index ${index}`);
    }
    return slots;
  });
}

/**
 * Reads item definition files and maps each equipment graphic to the body
 * slot it covers. Items of types that are not drawn on the body are ignored.
 */
export function parseItemSlots(sources: readonly string[]): Record<string, Slot> {
  const slots: Record<string, Slot> = {};
  const record = (type: string | null, gfx: string | null): void => {
    if (!type || !gfx || !isSlot(type)) return;
    const known = slots[gfx];
    if (known && known !== type) {
      throw new Error(`graphic "${gfx}" is used for both ${known} and ${type}`);
    }
    slots[gfx] = type;
  };

  for (const source of sources) {
    let type: string | null = null;
    let gfx: string | null = null;
    for (const line of meaningfulLines(source)) {
      if (line.text === "[item]") {
        record(type, gfx);
        type = null;
        gfx = null;
        continue;
      }
      const pair = keyValue(line.text);
      if (pair?.[0] === "item_type") type = pair[1];
      if (pair?.[0] === "gfx") gfx = pair[1];
    }
    record(type, gfx);
  }
  return slots;
}
