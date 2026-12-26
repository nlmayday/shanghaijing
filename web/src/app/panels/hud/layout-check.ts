// HUD 布局编辑的检查、吸附与预设（UI-SET-002）：只有编辑模式和读取后的合法性检查用，单独分包，不进世界包（总指挥 2026-12-26 世界包减重）。
// 合法性在四档分辨率下都检查：不出安全边距、不进中央 60% 区域、互相不重叠（与 hud-layout.test.ts 同一条规则）。
import { CENTER_FRACTION, HUD_EDGE, HUD_LAYOUT, placeRects, type PlacedRect } from "./hud-layout";
import { BLOCK_OF, EDIT_BLOCKS, SCALE_RANGE, editRects, round2, type BlockEdit, type EditBlockId, type HudLayoutEdits } from "./layout-edit";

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

