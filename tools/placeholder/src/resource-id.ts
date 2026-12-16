/**
 * Resource IDs per 03_content/13 §2: {domain}_{object}_{variant}_{asset_type}_V{三位版本}.
 * The asset types are the ones tools/art_check.py accepts plus the runtime
 * kinds the Flare conversion produces (SPRITE, TILESET).
 */

export const DOMAINS = ["CHR", "SKL", "EQP", "SOL", "MON", "ENV", "VFX", "UI", "CIN"] as const;
export type Domain = (typeof DOMAINS)[number];

/** Pixel size of each asset type (03_content/13 §6.1, §13; art/STYLE.md via tools/art_check.py). */
export const CATEGORY_SPECS = {
  ICON: { width: 512, height: 512, kind: "icon" },
  PORTRAIT: { width: 1024, height: 1536, kind: "portrait" },
  // NPC 半身立绘（P2-E06）：与立绘同为竖图，长边 1536。
  BUST: { width: 1024, height: 1536, kind: "bust" },
  ART: { width: 1536, height: 1024, kind: "art" },
  EMBLEM: { width: 512, height: 512, kind: "emblem" },
  DECOR: { width: 512, height: 512, kind: "decor" },
  GROUND: { width: 1024, height: 1024, kind: "ground" },
  LANDMARK: { width: 1024, height: 1024, kind: "landmark" },
  SPRITE: { width: 256, height: 256, kind: "sprite" },
  TILESET: { width: 192, height: 96, kind: "tileset" },
  // 界面宽幅背景插画：长边不少于 1600、宽高比 1.6–1.95（tools/art_check.py ILLUST）。
  ILLUST: { width: 1600, height: 900, kind: "illust" },
  // 世界地表图集（青丘外围等），占位为单张方图。
  ATLAS: { width: 1024, height: 1024, kind: "atlas" },
} as const;
export type AssetType = keyof typeof CATEGORY_SPECS;

export interface ResourceId {
  readonly id: string;
  readonly domain: Domain;
  readonly object: string;
  readonly variant: string;
  readonly assetType: AssetType;
  readonly version: number;
}

const ID_RE = new RegExp(
  `^(${DOMAINS.join("|")})_([A-Z0-9]+)_([A-Z0-9]+)_(${Object.keys(CATEGORY_SPECS).join("|")})_V(\\d{3})$`,
);

export function isResourceId(text: string): boolean {
  return ID_RE.test(text);
}

export function parseResourceId(text: string): ResourceId | null {
  const m = ID_RE.exec(text);
  if (!m) return null;
  return {
    id: text,
    domain: m[1] as Domain,
    object: m[2]!,
    variant: m[3]!,
    assetType: m[4] as AssetType,
    version: Number(m[5]),
  };
}

/** Placeholders of one category share a background colour. */
export function categoryOf(id: ResourceId): string {
  return `${id.domain}_${id.assetType}`;
}
