// 世界画面的颜色只取 tokens.css 的 --world-* 变量（AGENTS.md §7），这里换成 PixiJS 要的数值。

import type { FloaterKind } from "./damage-floaters";

export const PALETTE_KEYS = [
  "bg",
  "ground",
  "grid",
  "blocker",
  "safe",
  "spawn",
  "elite",
  "boss",
  "extract",
  "portal",
  "landmark",
  "player",
  "unit",
  "outline",
  "hp-fill",
  "hp-back",
  "label",
  "select",
  "ground-dark",
  "ground-light",
  "ground-lighter",
  "dirt",
  "dirt-dark",
  "dirt-light",
  "tuft",
  "pebble",
  "stone-dark",
  "stone",
  "stone-light",
  "stone-seam",
  "water",
  "water-light",
  "ripple",
  "hover-player",
  "fx-sword",
] as const;

export type PaletteKey = (typeof PALETTE_KEYS)[number];
export type Palette = Readonly<Record<PaletteKey, number>>;

export function parseCssColor(value: string): number {
  const m = /^#([0-9a-f]{6})$/iu.exec(value.trim());
  if (!m?.[1]) throw new Error(`world palette expects #rrggbb, got "${value}"`);
  return Number.parseInt(m[1], 16);
}

export function readPalette(read: (name: string) => string): Palette {
  const entries = PALETTE_KEYS.map((k) => [k, parseCssColor(read(`--world-${k}`))] as const);
  return Object.fromEntries(entries) as Palette;
}

export type DamagePalette = Readonly<Record<FloaterKind, number>>;

/** 伤害数字五种样式的颜色（tokens 的 --dmg-*）。 */
export function readDamagePalette(read: (name: string) => string): DamagePalette {
  const color = (kind: FloaterKind): number => parseCssColor(read(`--dmg-${kind}`));
  return { hit: color("hit"), crit: color("crit"), dot: color("dot"), taken: color("taken"), shield: color("shield") };
}

export function readDocumentDamagePalette(): DamagePalette {
  const style = getComputedStyle(document.documentElement);
  return readDamagePalette((name) => style.getPropertyValue(name));
}

export function readDocumentPalette(): Palette {
  const style = getComputedStyle(document.documentElement);
  return readPalette((name) => style.getPropertyValue(name));
}
