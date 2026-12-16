import { GLYPH_HEIGHT, GLYPH_WIDTH, glyphPixel } from "./font.ts";
import { encodePng } from "./png.ts";
import { CATEGORY_SPECS, type Domain, type ResourceId } from "./resource-id.ts";

/**
 * Placeholder image for a resource ID (docs/tasks/README.md §8): a flat
 * background shared by its category, the ID written on it in the built-in
 * bitmap font, one segment per line. Fully deterministic.
 */
export interface Placeholder {
  readonly png: Buffer;
  readonly width: number;
  readonly height: number;
  readonly lines: readonly string[];
  readonly textBox: { readonly left: number; readonly top: number; readonly right: number; readonly bottom: number };
}

type Rgb = readonly [number, number, number];

/** One muted base hue per domain, darkened per asset type so categories differ. */
const DOMAIN_COLOURS: Readonly<Record<Domain, Rgb>> = {
  CHR: [92, 74, 112],
  SKL: [44, 86, 122],
  EQP: [118, 84, 44],
  SOL: [52, 108, 84],
  MON: [124, 52, 52],
  ENV: [70, 96, 56],
  VFX: [110, 64, 110],
  UI: [80, 80, 88],
  CIN: [60, 60, 60],
};
const TYPE_SHADE: Readonly<Record<keyof typeof CATEGORY_SPECS, number>> = {
  ICON: 0,
  PORTRAIT: 12,
  BUST: 66,
  ART: 24,
  EMBLEM: 36,
  DECOR: 48,
  GROUND: 18,
  LANDMARK: 30,
  SPRITE: 42,
  TILESET: 54,
  ILLUST: 6,
  ATLAS: 60,
};
const TEXT: Rgb = [240, 236, 224];
/** Space between glyphs and lines, in glyph pixels. */
const GAP = 1;
const MARGIN_RATIO = 0.12;

export function backgroundOf(id: ResourceId): Rgb {
  const [r, g, b] = DOMAIN_COLOURS[id.domain];
  const d = TYPE_SHADE[id.assetType];
  return [Math.max(0, r - d), Math.max(0, g - d), Math.max(0, b - d)];
}

export function renderPlaceholder(id: ResourceId): Placeholder {
  const { width, height }: { width: number; height: number } = CATEGORY_SPECS[id.assetType];
  const lines = id.id.split("_").reduce<string[]>((acc, part, i, parts) => {
    // Keep the trailing "_V001" with the asset type so the version stays readable.
    if (i === parts.length - 1) acc[acc.length - 1] += `_${part}`;
    else acc.push(part);
    return acc;
  }, []);
  const longest = Math.max(...lines.map((l) => l.length));
  const cellW = GLYPH_WIDTH + GAP;
  const cellH = GLYPH_HEIGHT + GAP * 2;
  const usableW = width * (1 - 2 * MARGIN_RATIO);
  const usableH = height * (1 - 2 * MARGIN_RATIO);
  const scale = Math.max(1, Math.floor(Math.min(usableW / (longest * cellW), usableH / (lines.length * cellH))));
  const blockH = lines.length * cellH * scale;
  const top = Math.floor((height - blockH) / 2);

  const rgba = new Uint8Array(width * height * 4);
  const bg = backgroundOf(id);
  for (let i = 0; i < width * height; i++) rgba.set([bg[0], bg[1], bg[2], 255], i * 4);

  let left = width;
  let right = 0;
  lines.forEach((line, row) => {
    const lineW = line.length * cellW * scale - GAP * scale;
    const x0 = Math.floor((width - lineW) / 2);
    left = Math.min(left, x0);
    right = Math.max(right, x0 + lineW);
    const y0 = top + row * cellH * scale + GAP * scale;
    [...line].forEach((ch, col) => drawGlyph(rgba, width, ch, x0 + col * cellW * scale, y0, scale));
  });
  return {
    png: encodePng(width, height, rgba),
    width,
    height,
    lines,
    textBox: { left, top, right, bottom: top + blockH },
  };
}

function drawGlyph(rgba: Uint8Array, width: number, ch: string, x0: number, y0: number, scale: number): void {
  for (let gy = 0; gy < GLYPH_HEIGHT; gy++) {
    for (let gx = 0; gx < GLYPH_WIDTH; gx++) {
      if (!glyphPixel(ch, gx, gy)) continue;
      for (let dy = 0; dy < scale; dy++) {
        const row = (y0 + gy * scale + dy) * width;
        for (let dx = 0; dx < scale; dx++) rgba.set([TEXT[0], TEXT[1], TEXT[2], 255], (row + x0 + gx * scale + dx) * 4);
      }
    }
  }
}
