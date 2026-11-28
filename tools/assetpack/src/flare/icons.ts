import { defError, keyValue, meaningfulLines } from "./lines.ts";

/** Where the item icons live and how big one icon is. */
export interface IconSet {
  /** Mod-relative path of the sheet that holds icon 0 onwards. */
  readonly image: string;
  /** Side of one square icon, in pixels. */
  readonly size: number;
}

const MAX_ICON_SIZE = 512;

/**
 * Reads the base icon sheet from engine/icons.txt and the icon size from
 * engine/resolutions.txt. Only the sheet that starts at icon 0 is used;
 * overlay sets with a higher starting index are ignored.
 */
export function parseIconSet(iconsSource: string, iconsFile: string, resolutionsSource: string, resolutionsFile: string): IconSet {
  let image: string | null = null;
  for (const line of meaningfulLines(iconsSource)) {
    const pair = keyValue(line.text);
    if (!pair || pair[0] !== "icon_set") continue;
    const [start = "", path = ""] = pair[1].split(",").map((part) => part.trim());
    if (!/^\d+$/.test(start) || path === "") {
      throw defError(iconsFile, line, "icon_set needs a starting index and an image path");
    }
    if (Number(start) === 0) image = path;
  }
  if (image === null) {
    throw new Error(`${iconsFile}: no icon_set starts at index 0`);
  }

  let size: number | null = null;
  for (const line of meaningfulLines(resolutionsSource)) {
    const pair = keyValue(line.text);
    if (!pair || pair[0] !== "icon_size") continue;
    if (!/^\d+$/.test(pair[1]) || Number(pair[1]) < 1 || Number(pair[1]) > MAX_ICON_SIZE) {
      throw defError(resolutionsFile, line, `icon_size must be a whole number from 1 to ${MAX_ICON_SIZE}`);
    }
    size = Number(pair[1]);
  }
  if (size === null) {
    throw new Error(`${resolutionsFile}: icon_size is missing`);
  }
  return { image, size };
}
