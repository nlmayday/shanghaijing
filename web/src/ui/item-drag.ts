// 跨面板拖物品（P2-C17）：背包格拖起时除了“格位号”（背包内移动用）还带一份物品身份，
// 快捷栏等其他面板按它判断能不能放。两种数据类型分开，互不影响。
import type { ItemGlyphCategory } from "./types";

export const ITEM_DRAG_TYPE = "application/x-shj-item";

export interface ItemDragPayload {
  readonly templateId: string;
  readonly category: ItemGlyphCategory;
}

const CATEGORIES: readonly string[] = ["equipment", "soul", "material", "consumable"];

export const encodeItemDrag = (p: ItemDragPayload): string => JSON.stringify(p);

/** 拖来的数据来自浏览器，按不可信输入解析；不合格返回 null。 */
export function decodeItemDrag(raw: string): ItemDragPayload | null {
  try {
    const v: unknown = JSON.parse(raw);
    if (typeof v !== "object" || v === null) return null;
    const { templateId, category } = v as Record<string, unknown>;
    if (typeof templateId !== "string" || templateId === "" || typeof category !== "string" || !CATEGORIES.includes(category)) return null;
    return { templateId, category: category as ItemGlyphCategory };
  } catch {
    return null;
  }
}
