// HUD 布局编辑（UI-SET-002 后一半，04_ux/02 §2、§5.1；总指挥 2026-12-26）：玩家可拖动、缩放的主要 HUD 块，
// 改动按块记成屏幕方向的位移与缩放，换算回 hud-layout.ts 的锚点坐标（所以 CSS 照旧按锚点定位）。
// 这里只有世界包常驻的部分（块、换算、读写本机）；合法性检查、吸附、预设在 layout-check.ts（编辑分包）。只存本机。
import { HUD_LAYOUT, MAP_BUTTON_IDS, type HudRect } from "./hud-layout";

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
export const SCALE_RANGE = { min: 0.8, max: 1.25, step: 0.05 } as const;

export const BLOCK_OF = new Map<string, EditBlock>(EDIT_BLOCKS.flatMap((b) => b.members.map((id) => [id, b] as const)));
const isCenter = (r: HudRect): boolean => r.anchor === "top-center" || r.anchor === "bottom-center";
const isRight = (r: HudRect): boolean => r.anchor === "top-right" || r.anchor === "bottom-right";
const isBottom = (r: HudRect): boolean => r.anchor.startsWith("bottom");
export const round2 = (n: number): number => Math.round(n * 100) / 100;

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

/** 本机存储（同设置：只用读写两个方法；不可用时为空）。 */
export type HudLayoutStorage = Pick<Storage, "getItem" | "setItem"> | null;

/** 读本机保存的布局；没存过、坏数据都回到默认。会不会重叠由 layout-check 查（编辑分包，布局状态建好后懒加载）。 */
export function loadHudLayout(storage: HudLayoutStorage): HudLayoutEdits {
  try {
    const raw = storage?.getItem(STORAGE_KEY) ?? null;
    if (raw === null) return {};
    return parseEdits(raw) ?? {};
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
