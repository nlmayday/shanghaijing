import { type DefLine, defError, keyValue, meaningfulLines, parseIntegers } from "./lines.ts";

/** A frame rectangle in a sprite sheet: x, y, width, height, anchor x, anchor y. */
export type FrameRect = readonly [number, number, number, number, number, number];

export type LoopType = "looped" | "back_forth" | "play_once";

export interface Action {
  /** Name of the sheet the frames are cut from; "" for a single-sheet sprite. */
  readonly sheet: string;
  /** Duration of one full pass over the frames. */
  readonly durationMs: number;
  readonly loop: LoopType;
  /** frames[frameIndex][direction]. */
  readonly frames: readonly (readonly FrameRect[])[];
}

/** One Flare animation definition file. */
export interface AnimationDef {
  /** Sheet name -> image path. Single-sheet sprites use the name "". */
  readonly images: Readonly<Record<string, string>>;
  /** Path of another definition this one reuses, for tinted variants. */
  readonly include: string | null;
  /** Colour multiplier applied to the included sprite, as 0-255 RGB. */
  readonly tint: readonly [number, number, number] | null;
  readonly actions: Readonly<Record<string, Action>>;
}

const LOOP_TYPES: readonly string[] = ["looped", "back_forth", "play_once"];
const INCLUDE_PREFIX = "INCLUDE ";

interface ActionDraft {
  readonly name: string;
  readonly start: DefLine;
  frameCount: number | null;
  durationMs: number | null;
  loop: LoopType | null;
  readonly cells: Map<number, Map<number, FrameRect>>;
  /** Every sheet name the action's frames mention. */
  readonly sheets: Set<string>;
}

/** Parses a duration such as `800ms` or `1s` into milliseconds. */
export function parseDuration(text: string): number {
  const match = /^(\d+(?:\.\d+)?)(ms|s)$/.exec(text.trim());
  if (!match) {
    throw new Error(`unsupported duration "${text}"`);
  }
  const value = Number(match[1]);
  return Math.round(match[2] === "s" ? value * 1000 : value);
}

function parseTint(file: string, line: DefLine, value: string): readonly [number, number, number] {
  const numbers = parseIntegers(value);
  if (!numbers || numbers.length !== 3 || numbers.some((n) => n < 0 || n > 255)) {
    throw defError(file, line, "color_mod must be three numbers from 0 to 255");
  }
  return [numbers[0] ?? 0, numbers[1] ?? 0, numbers[2] ?? 0];
}

/** Number of numeric fields in a frame line; an optional name may follow them. */
const FRAME_FIELDS = 8;

function addFrame(file: string, line: DefLine, draft: ActionDraft, value: string): void {
  const fields = value.split(",");
  const hasName = fields.length === FRAME_FIELDS + 1 && !/^-?\d+$/.test((fields[FRAME_FIELDS] ?? "").trim());
  const numbers = parseIntegers((hasName ? fields.slice(0, FRAME_FIELDS) : fields).join(","));
  if (!numbers || numbers.length !== FRAME_FIELDS || numbers.slice(0, 6).some((n) => n < 0)) {
    throw defError(file, line, "frame needs index, direction, x, y, w, h, ox, oy as whole numbers");
  }
  const [index = 0, direction = 0, x = 0, y = 0, w = 0, h = 0, ox = 0, oy = 0] = numbers;
  draft.sheets.add(hasName ? (fields[FRAME_FIELDS] ?? "").trim() : "");
  const row = draft.cells.get(index) ?? new Map<number, FrameRect>();
  row.set(direction, [x, y, w, h, ox, oy]);
  draft.cells.set(index, row);
}

function applySetting(file: string, line: DefLine, draft: ActionDraft, key: string, value: string): void {
  switch (key) {
    case "frames":
      draft.frameCount = Number(value);
      break;
    case "duration":
      try {
        draft.durationMs = parseDuration(value);
      } catch {
        throw defError(file, line, "unsupported duration");
      }
      break;
    case "type":
      if (!LOOP_TYPES.includes(value)) {
        throw defError(file, line, `unknown animation type "${value}"`);
      }
      draft.loop = value as LoopType;
      break;
    case "frame":
      addFrame(file, line, draft, value);
      break;
    default:
      // active_frame and friends describe gameplay timing we do not use yet.
      break;
  }
}

/** Turns the collected cells into a dense frames[index][direction] table. */
function finishAction(file: string, draft: ActionDraft): Action {
  const { frameCount, durationMs, loop } = draft;
  if (frameCount === null || !Number.isInteger(frameCount) || frameCount <= 0 || durationMs === null || loop === null) {
    throw defError(file, draft.start, "action needs frames, duration and type");
  }
  const directions = draft.cells.get(0)?.size ?? 0;
  const frames: FrameRect[][] = [];
  for (let index = 0; index < frameCount; index++) {
    const row = draft.cells.get(index);
    if (!row) {
      throw defError(file, draft.start, `action declares ${frameCount} frames but frame ${index} is missing`);
    }
    if (row.size !== directions) {
      throw defError(file, draft.start, `frame ${index} has ${row.size} directions, expected ${directions}`);
    }
    frames.push(directionsInOrder(file, draft, row));
  }
  if (draft.sheets.size > 1) {
    throw defError(file, draft.start, "action takes frames from more than one sheet");
  }
  const [sheet = ""] = draft.sheets;
  return { sheet, durationMs, loop, frames };
}

function directionsInOrder(file: string, draft: ActionDraft, row: Map<number, FrameRect>): FrameRect[] {
  const out: FrameRect[] = [];
  for (let direction = 0; direction < row.size; direction++) {
    const rect = row.get(direction);
    if (!rect) {
      throw defError(file, draft.start, `direction ${direction} is missing; directions must be numbered from 0`);
    }
    out.push(rect);
  }
  return out;
}

/** Parses one Flare animation definition. `file` is only used in error messages. */
export function parseAnimation(source: string, file: string): AnimationDef {
  const images: Record<string, string> = {};
  let include: string | null = null;
  let tint: readonly [number, number, number] | null = null;
  const drafts: ActionDraft[] = [];

  for (const line of meaningfulLines(source)) {
    if (line.text.startsWith(INCLUDE_PREFIX)) {
      include = line.text.slice(INCLUDE_PREFIX.length).trim();
      continue;
    }
    if (line.text.startsWith("[") && line.text.endsWith("]")) {
      drafts.push({
        name: line.text.slice(1, -1),
        start: line,
        frameCount: null,
        durationMs: null,
        loop: null,
        cells: new Map(),
        sheets: new Set(),
      });
      continue;
    }
    const pair = keyValue(line.text);
    if (!pair) continue;
    const [key, value] = pair;
    const draft = drafts.at(-1);
    if (key === "image") {
      // `image=path` or, for sprites split over several sheets, `image=path,name`.
      const [path = "", name = ""] = value.split(",").map((part) => part.trim());
      images[name] = path;
    } else if (key === "color_mod") {
      tint = parseTint(file, line, value);
    } else if (draft) {
      applySetting(file, line, draft, key, value);
    } else if (key === "frame") {
      throw defError(file, line, "frame outside of an action");
    }
  }

  const actions: Record<string, Action> = {};
  for (const draft of drafts) {
    const action = finishAction(file, draft);
    if (Object.keys(images).length > 0 && !Object.hasOwn(images, action.sheet)) {
      throw defError(file, draft.start, `action uses unknown sheet "${action.sheet}"`);
    }
    actions[draft.name] = action;
  }
  return { images, include, tint, actions };
}
