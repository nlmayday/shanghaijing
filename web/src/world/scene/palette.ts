// 世界画面的颜色只取 tokens.css 的 --world-* 变量（AGENTS.md §7），这里换成 PixiJS 要的数值。

import type { QualityId } from "../../ui/types";
import type { FloaterKind } from "./damage-floaters";

export const PALETTE_KEYS = [
  "bg",
  "ground",
  "grid",
  "blocker",
  "blocker-top",
  "blocker-side-lit",
  "blocker-side",
  "blocker-shadow",
  "cliff-shade",
  "plateau-grass",
  "safe",
  "spawn",
  "elite",
  "site-elite",
  "rare",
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
  "npc",
  "npc-teal",
  "npc-white",
  "npc-olive",
  "npc-slate",
  "npc-cream",
  "npc-greyteal",
  "npc-brocade",
  "npc-grey",
  "npc-leather",
  "npc-darkgrey",
  "npc-gold",
  "npc-jade",
  "npc-navy",
  "npc-silver",
  "fx-sword",
  "veil",
  "quest",
  "super-armor",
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

/** 伤害与治疗数字六种样式的颜色（tokens 的 --dmg-*）。 */
export function readDamagePalette(read: (name: string) => string): DamagePalette {
  const color = (kind: FloaterKind): number => parseCssColor(read(`--dmg-${kind}`));
  return { hit: color("hit"), crit: color("crit"), dot: color("dot"), taken: color("taken"), shield: color("shield"), heal: color("heal"), resist: color("resist") };
}

export function readDocumentDamagePalette(): DamagePalette {
  const style = getComputedStyle(document.documentElement);
  return readDamagePalette((name) => style.getPropertyValue(name));
}

export function readDocumentPalette(): Palette {
  const style = getComputedStyle(document.documentElement);
  return readPalette((name) => style.getPropertyValue(name));
}

/** 地面掉落的颜色（P2-C13）：品阶色取物品格同一套品质色 --q-*，归属标记取敌我关系色，强提示取危险色。 */
export interface LootPalette {
  readonly quality: Readonly<Record<QualityId, number>>;
  readonly ownerSelf: number;
  readonly ownerOther: number;
  readonly urgent: number;
  /** 名称底衬（深色，保证地面上可读）。 */
  readonly backing: number;
}

export function readLootPalette(read: (name: string) => string): LootPalette {
  const q = (id: QualityId): number => parseCssColor(read(`--q-${id}`));
  return {
    quality: { fan: q("fan"), ling: q("ling"), bao: q("bao"), xian: q("xian"), shen: q("shen") },
    ownerSelf: parseCssColor(read("--rel-self")),
    ownerOther: parseCssColor(read("--rel-neutral")),
    urgent: parseCssColor(read("--c-danger")),
    backing: parseCssColor(read("--c-ink")),
  };
}

export function readDocumentLootPalette(): LootPalette {
  const style = getComputedStyle(document.documentElement);
  return readLootPalette((name) => style.getPropertyValue(name));
}
