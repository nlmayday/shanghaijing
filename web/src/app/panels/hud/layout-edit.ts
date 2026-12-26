// HUD 布局编辑（UI-SET-002 后一半，04_ux/02 §2、§5.1；总指挥 2026-12-26）：玩家可拖动、缩放的主要 HUD 块，
// 改动按块记成屏幕方向的位移与缩放，换算回 hud-layout.ts 的锚点坐标（所以 CSS 照旧按锚点定位）。
// 合法性在四档分辨率下都检查：不出安全边距、不进中央 60% 区域、互相不重叠（与 hud-layout.test.ts 同一条规则）。只存本机。
import { CENTER_FRACTION, HUD_EDGE, HUD_LAYOUT, MAP_BUTTON_IDS, placeRects, type HudRect, type PlacedRect } from "./hud-layout";

export type EditBlockId = "quest-tracker" | "chat" | "minimap" | "hotbar" | "target";

export interface EditBlock {
  readonly id: EditBlockId;
  readonly members: readonly string[];
  /** 聊天框不缩放：它的尺寸用自己的拖角调（useChatSize）。 */
  readonly scalable: boolean;
}

export interface BlockEdit {
  /** 屏幕方向的位移（像素，右、下为正）。 */
  readonly dx: number;
  readonly dy: number;
  readonly scale: number;
}

export type HudLayoutEdits = Readonly<Partial<Record<EditBlockId, BlockEdit>>>;

const HOTBAR_MEMBERS = HUD_LAYOUT.filter((r) => r.dockPush === true).map((r) => r.id);

export const EDIT_BLOCKS: readonly EditBlock[] = [
  { id: "quest-tracker", members: ["quest-tracker"], scalable: true },
  { id: "chat", members: ["chat"], scalable: false },
  { id: "minimap", members: ["map-name", "net", "minimap", "map-info", ...MAP_BUTTON_IDS], scalable: true },
  { id: "hotbar", members: HOTBAR_MEMBERS, scalable: true },
  { id: "target", members: ["target"], scalable: true },
];

/** 检查的四档分辨率：最低支持、设计基准、21:9 宽屏、2K。 */
export const EDIT_VIEWPORTS = [
  { w: 1280, h: 720 },
  { w: 1920, h: 1080 },
  { w: 2520, h: 1080 },
  { w: 2560, h: 1440 },
] as const;

/**
 * 被编辑的块离屏幕边至少这么远（默认布局里本来就更近的格子以默认距离为限）。04_ux/02 §2 写 PC 四边 16px，但现行默认布局（DEC-2026-167，mir3 对照）贴边 10px；
 * 编辑沿用默认布局的 10px，差异已报总指挥。
 */
export const EDIT_MARGIN = HUD_EDGE;
export const EDIT_GRID = 8;
/** 离贴边线不到这么远（或已越过它）时贴上去；小于一格网格，离边一格的位置不会被吸回去。 */
const EDGE_SNAP = 6;
export const SCALE_RANGE = { min: 0.8, max: 1.25, step: 0.05 } as const;

const BLOCK_OF = new Map<string, EditBlock>(EDIT_BLOCKS.flatMap((b) => b.members.map((id) => [id, b] as const)));
const isCenter = (r: HudRect): boolean => r.anchor === "top-center" || r.anchor === "bottom-center";
const isRight = (r: HudRect): boolean => r.anchor === "top-right" || r.anchor === "bottom-right";
const isBottom = (r: HudRect): boolean => r.anchor.startsWith("bottom");
const round2 = (n: number): number => Math.round(n * 100) / 100;

/** 缩放原点（锚点坐标）：边锚定取离锚边最近处；居中锚定取一组外框的水平中点。y 取离锚边最近处。 */
function originOf(rects: readonly HudRect[]): { readonly x: number; readonly y: number } {
  const first = rects[0];
  const y = Math.min(...rects.map((r) => r.y));
  if (first === undefined || !isCenter(first)) return { x: Math.min(...rects.map((r) => r.x)), y };
  const left = Math.min(...rects.map((r) => r.x - r.w / 2));
  const right = Math.max(...rects.map((r) => r.x + r.w / 2));
  return { x: (left + right) / 2, y };
}

function applyEdit(r: HudRect, e: BlockEdit, o: { readonly x: number; readonly y: number }): HudRect {
  const s = e.scale;
  const x = o.x + (r.x - o.x) * s;
  const y = o.y + (r.y - o.y) * s;
  return { ...r, x: x + (isRight(r) ? -e.dx : e.dx), y: y + (isBottom(r) ? -e.dy : e.dy), w: r.w * s, h: r.h * s };
}

/** 套上改动后的布局规格（没改动的格子原样）。 */
export function editRects(edits: HudLayoutEdits, layout: readonly HudRect[] = HUD_LAYOUT): readonly HudRect[] {
  const origins = new Map<EditBlockId, { readonly x: number; readonly y: number }>();
  for (const b of EDIT_BLOCKS) {
    if (edits[b.id] !== undefined) origins.set(b.id, originOf(layout.filter((r) => b.members.includes(r.id) && r.transient !== true)));
  }
  return layout.map((r) => {
    const b = BLOCK_OF.get(r.id);
    const e = b === undefined ? undefined : edits[b.id];
    const o = b === undefined ? undefined : origins.get(b.id);
    return e === undefined || o === undefined ? r : applyEdit(r, e, o);
  });
}

/** 一块（常驻格子）在某个窗口下的外框。 */
export function blockBounds(id: EditBlockId, edits: HudLayoutEdits, w: number, h: number): Omit<PlacedRect, "id" | "interactive"> {
  const members = EDIT_BLOCKS.find((b) => b.id === id)?.members ?? [];
  const placed = placeRects(editRects(edits), w, h).filter((r) => members.includes(r.id) && HUD_LAYOUT.find((x) => x.id === r.id)?.transient !== true);
  return {
    left: Math.min(...placed.map((r) => r.left)),
    top: Math.min(...placed.map((r) => r.top)),
    right: Math.max(...placed.map((r) => r.right)),
    bottom: Math.max(...placed.map((r) => r.bottom)),
  };
}

export function stepScale(scale: number, dir: 1 | -1): number {
  return round2(Math.min(SCALE_RANGE.max, Math.max(SCALE_RANGE.min, scale + dir * SCALE_RANGE.step)));
}

export interface LayoutProblem {
  readonly kind: "margin" | "center" | "overlap";
  readonly viewport: string;
  readonly ids: readonly string[];
}

const BACKDROPS = new Set(HUD_LAYOUT.filter((r) => r.backdrop === true).map((r) => r.id));
const intersects = (a: Box, b: Box): boolean => a.left < b.right && a.right > b.left && a.top < b.bottom && a.bottom > b.top;
const inside = (a: Box, b: Box): boolean => a.left >= b.left && a.right <= b.right && a.top >= b.top && a.bottom <= b.bottom;
type Box = Omit<PlacedRect, "id" | "interactive">;

function overlaps(placed: readonly PlacedRect[]): readonly (readonly [string, string])[] {
  const out: (readonly [string, string])[] = [];
  for (const [i, a] of placed.entries()) {
    for (const b of placed.slice(i + 1)) {
      if ((BACKDROPS.has(b.id) && inside(a, b)) || (BACKDROPS.has(a.id) && inside(b, a))) continue;
      if (intersects(a, b)) out.push([a.id, b.id]);
    }
  }
  return out;
}

function problemsAt(edits: HudLayoutEdits, w: number, h: number): readonly LayoutProblem[] {
  const viewport = `${w}×${h}`;
  const placed = placeRects(editRects(edits).filter((r) => r.transient !== true), w, h);
  const mx = (w * (1 - CENTER_FRACTION)) / 2;
  const my = (h * (1 - CENTER_FRACTION)) / 2;
  const center = { left: mx, top: my, right: w - mx, bottom: h - my };
  const edited = (id: string): boolean => {
    const b = BLOCK_OF.get(id);
    return b !== undefined && edits[b.id] !== undefined;
  };
  // 每格离各边不近于 EDIT_MARGIN；默认就比它近的（地图名、延迟离上边 6）不近于默认距离。
  const defaults = new Map(placeRects(HUD_LAYOUT, w, h).map((r) => [r.id, r] as const));
  const tooClose = (r: PlacedRect): boolean => {
    const d = defaults.get(r.id);
    if (d === undefined) return false;
    const m = (def: number): number => Math.min(EDIT_MARGIN, def);
    return r.left < m(d.left) || r.top < m(d.top) || w - r.right < m(w - d.right) || h - r.bottom < m(h - d.bottom);
  };
  const out: LayoutProblem[] = [];
  const outside = placed.filter((r) => edited(r.id) && tooClose(r));
  if (outside.length > 0) out.push({ kind: "margin", viewport, ids: outside.map((r) => r.id) });
  const inCenter = placed.filter((r) => intersects(r, center));
  if (inCenter.length > 0) out.push({ kind: "center", viewport, ids: inCenter.map((r) => r.id) });
  for (const pair of overlaps(placed)) out.push({ kind: "overlap", viewport, ids: pair });
  return out;
}

/** 四档分辨率下的问题；空表示合法。 */
export function layoutProblems(edits: HudLayoutEdits): readonly LayoutProblem[] {
  return EDIT_VIEWPORTS.flatMap((v) => problemsAt(edits, v.w, v.h));
}

const snapGrid = (n: number): number => Math.round(n / EDIT_GRID) * EDIT_GRID;

/** 一边的贴边量：离边 dist、贴边线 line；在线内 EDGE_SNAP 以内或已越线时返回补到线上的位移（朝屏幕里为正）。 */
const edgePull = (dist: number, line: number): number => (dist < line + EDGE_SNAP ? line - dist : 0);

/**
 * 位移吸附网格；吸附后外框靠近屏幕边时贴到贴边线上（按当前窗口量）。贴边线是安全边距，
 * 默认就比它更靠边的块（小地图一组离上边 6）以默认距离为线，不会被推离默认位置。
 */
export function snapEdit(id: EditBlockId, e: BlockEdit, edits: HudLayoutEdits, w: number, h: number): BlockEdit {
  const grid = { ...e, dx: snapGrid(e.dx), dy: snapGrid(e.dy) };
  const b = blockBounds(id, { ...edits, [id]: grid }, w, h);
  const d = blockBounds(id, {}, w, h);
  const line = { left: Math.min(EDIT_MARGIN, d.left), top: Math.min(EDIT_MARGIN, d.top), right: Math.min(EDIT_MARGIN, w - d.right), bottom: Math.min(EDIT_MARGIN, h - d.bottom) };
  const left = edgePull(b.left, line.left);
  const right = edgePull(w - b.right, line.right);
  const top = edgePull(b.top, line.top);
  const bottom = edgePull(h - b.bottom, line.bottom);
  return { ...grid, dx: round2(grid.dx + (left !== 0 ? left : -right)), dy: round2(grid.dy + (top !== 0 ? top : -bottom)) };
}

export interface HudPreset {
  readonly id: "default" | "compact" | "wide";
  readonly edits: HudLayoutEdits;
}

const scaled = (scale: number): BlockEdit => ({ dx: 0, dy: 0, scale });

export const HUD_PRESETS: readonly HudPreset[] = [
  { id: "default", edits: {} },
  { id: "compact", edits: { hotbar: scaled(0.85), minimap: scaled(0.85), target: scaled(0.9), "quest-tracker": scaled(0.9) } },
  // 宽屏不放大技能栏：1280 宽时底座放大一点就压到聊天框（四档分辨率都要合法）。
  { id: "wide", edits: { minimap: scaled(1.15), target: scaled(1.1), "quest-tracker": scaled(1.05) } },
];

const STORAGE_KEY = "shj.hud-layout.v1";
const BLOCK_IDS = new Set<string>(EDIT_BLOCKS.map((b) => b.id));

function parseEdit(v: unknown): BlockEdit | null {
  if (typeof v !== "object" || v === null) return null;
  const { dx, dy, scale } = v as Record<string, unknown>;
  if (typeof dx !== "number" || typeof dy !== "number" || typeof scale !== "number") return null;
  if (![dx, dy, scale].every(Number.isFinite) || scale < SCALE_RANGE.min || scale > SCALE_RANGE.max) return null;
  return { dx, dy, scale };
}

function parseEdits(raw: string): HudLayoutEdits | null {
  const v: unknown = JSON.parse(raw);
  if (typeof v !== "object" || v === null || Array.isArray(v)) return null;
  const out: Partial<Record<EditBlockId, BlockEdit>> = {};
  for (const [k, x] of Object.entries(v)) {
    const e = parseEdit(x);
    if (!BLOCK_IDS.has(k) || e === null) return null;
    out[k as EditBlockId] = e;
  }
  return out;
}

/** 读本机保存的布局；没存过、坏数据、不合法（比如换了 HUD 版本后会重叠）都回到默认。 */
/** 本机存储（同设置：只用读写两个方法；不可用时为空）。 */
export type HudLayoutStorage = Pick<Storage, "getItem" | "setItem"> | null;

export function loadHudLayout(storage: HudLayoutStorage): HudLayoutEdits {
  try {
    const raw = storage?.getItem(STORAGE_KEY) ?? null;
    if (raw === null) return {};
    const edits = parseEdits(raw);
    return edits !== null && layoutProblems(edits).length === 0 ? edits : {};
  } catch {
    return {};
  }
}

/** 存本机；存储不可用时这次不存（编辑结果照样生效到关页为止）。 */
export function saveHudLayout(storage: HudLayoutStorage, edits: HudLayoutEdits): boolean {
  if (storage === null) return false;
  try {
    storage.setItem(STORAGE_KEY, JSON.stringify(edits));
    return true;
  } catch {
    return false;
  }
}
