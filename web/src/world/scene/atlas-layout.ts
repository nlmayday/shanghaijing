// 地表图集铺贴的纯计算（P1-C20）：切片、俯视到等距的仿射矩阵、材质边缘抖动。不碰 PixiJS。
// 路线带的外轮廓见 ground-outline.ts（P1-C19）。
import { worldToScreen } from "../projection";
import config from "../render-config.json";

export const ATLAS = config.ground.atlas;

export type Tile = readonly [col: number, row: number];
export type Pt = readonly [x: number, y: number];

/** 一张地表图集：资源 ID、材质到格、过渡对到格。格子大小、米数与过渡裁切全图集共用（ATLAS）。 */
export interface AtlasSpec {
  readonly id: string;
  readonly materials: Readonly<Record<string, Tile>>;
  readonly transitions: Readonly<Record<string, Tile>>;
  /** 按材质覆盖一格贴图的世界米数（砖块大小）；不给的材质用 ATLAS.tileMeters。 */
  readonly tileMeters?: Readonly<Record<string, number>>;
  /** 整张图集切片时的乘色（"#rrggbb"，multiply）：正式图到之前借别的图集调色顶上（w03 借 w02）。不给不染。 */
  readonly tint?: string;
  /** 按材质覆盖 tint。 */
  readonly tints?: Readonly<Record<string, string>>;
  /** 材质边缘抖动振幅（米）；不给用 ATLAS.jitterAmpM。城里街道是直线，给 0。 */
  readonly jitterAmpM?: number;
  /** 阻挡画法（blocker-style.ts）；不给按野外岩台。 */
  readonly blocker?: {
    readonly top: readonly string[];
    readonly heightM: number;
    readonly cliffs: boolean;
    readonly plateau: boolean;
    /** 这些 ID 前缀的阻挡不画（有摆件画它们，例如城墙）。 */
    readonly hideIdPrefixes?: readonly string[];
  };
}

const BY_MAP = config.ground.atlasByMap as unknown as Readonly<Record<string, AtlasSpec>>;

/** 地图用哪张图集（render-config ground.atlasByMap）；没配的用默认图集 ATLAS。 */
export function atlasFor(mapId: string): AtlasSpec {
  return BY_MAP[mapId] ?? (ATLAS as unknown as AtlasSpec);
}

/** 某材质切片时的乘色：材质有单独色用单独色，否则用整张图集的色；都没配为 undefined（不染）。 */
export function tintOf(spec: AtlasSpec, material: string): string | undefined {
  return spec.tints?.[material] ?? spec.tint;
}

/** 一格贴图覆盖的世界米数：图集按材质给了就用，否则 ATLAS.tileMeters。 */
export function tileMetersOf(material: string, spec: AtlasSpec = ATLAS as unknown as AtlasSpec): number {
  return spec.tileMeters?.[material] ?? ATLAS.tileMeters;
}

/** 材质名到图集格；不认识的按草地，图集没有草地时按第一格。 */
export function tileOf(material: string, spec: AtlasSpec = ATLAS as unknown as AtlasSpec): Tile {
  return spec.materials[material] ?? spec.materials["grass"] ?? [0, 0];
}

/** 每格像素：图集实际宽度 ÷ 列数。素材管线若缩放了图集（部署 d0b62023 时 2560 宽被缩成 1024），仍能取对格。 */
export function cellPxOf(imageWidth: number): number {
  return imageWidth / ATLAS.columns;
}

/** 某格在图集里的像素矩形（取整）；cellPx 默认是原尺寸的每格像素。 */
export function atlasTileRect([col, row]: Tile, cellPx: number = ATLAS.tilePx): { x: number; y: number; w: number; h: number } {
  const x = Math.round(col * cellPx);
  const y = Math.round(row * cellPx);
  return { x, y, w: Math.round((col + 1) * cellPx) - x, h: Math.round((row + 1) * cellPx) - y };
}

/** 世界米坐标 (x, y) → 屏幕逻辑像素的仿射矩阵：sx = a·x + c·y + tx，sy = b·x + d·y + ty。 */
export function projectionMatrix(): { a: number; b: number; c: number; d: number; tx: number; ty: number } {
  const o = worldToScreen({ x: 0, y: 0 });
  const ex = worldToScreen({ x: 1, y: 0 });
  const ey = worldToScreen({ x: 0, y: 1 });
  return { a: ex.sx - o.sx, b: ex.sy - o.sy, c: ey.sx - o.sx, d: ey.sy - o.sy, tx: o.sx, ty: o.sy };
}

/** 确定性的 [-1, 1) 噪声（按点坐标与种子哈希）。 */
function noise(x: number, y: number, seed: number): number {
  let h = Math.imul(Math.round(x * 1000) ^ seed, 0x27d4eb2d) ^ Math.imul(Math.round(y * 1000), 0x165667b1);
  h = Math.imul(h ^ (h >>> 15), 0x2c1b3c6d);
  h ^= h >>> 13;
  return ((h >>> 0) / 0x100000000) * 2 - 1;
}

/** 把闭合多边形的每条边按 step 米细分，细分点沿边的法向偏移不超过 amp 米（顶点不动）。 */
export function jitterRing(points: readonly Pt[], step: number, amp: number, seed: number): Pt[] {
  const out: Pt[] = [];
  for (let i = 0; i < points.length; i += 1) {
    const a = points[i] as Pt;
    const b = points[(i + 1) % points.length] as Pt;
    const len = Math.hypot(b[0] - a[0], b[1] - a[1]);
    const n = Math.max(1, Math.ceil(len / step));
    const nx = len === 0 ? 0 : -(b[1] - a[1]) / len;
    const ny = len === 0 ? 0 : (b[0] - a[0]) / len;
    out.push(a);
    for (let k = 1; k < n; k += 1) {
      const x = a[0] + ((b[0] - a[0]) * k) / n;
      const y = a[1] + ((b[1] - a[1]) * k) / n;
      const off = amp * noise(x, y, seed);
      out.push([x + nx * off, y + ny * off]);
    }
  }
  return out;
}

