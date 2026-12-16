// 聊天框调尺寸（窗口规格 9）：拖右上角、上边或右边调宽高。最小 300×120；最大不超过屏宽 40%、屏高 50%，
// 且右缘不进快捷栏底座（留与默认布局相同的空隙）。尺寸按角色存本地；窗口缩小时由 clampChatSize 收回合法范围。
import { CHAT_DOCK_GAP, HUD_LAYOUT, placeRects } from "./hud-layout";

export interface ChatSize {
  readonly w: number;
  readonly h: number;
}

export type ChatEdge = "top" | "right" | "corner";

interface View {
  readonly width: number;
  readonly height: number;
}

export const CHAT_MIN: ChatSize = { w: 300, h: 120 };
const MAX_W_FRACTION = 0.4;
const MAX_H_FRACTION = 0.5;
const STORAGE_PREFIX = "shj.chat-size.";

export function chatBounds(view: View): { readonly maxW: number; readonly maxH: number } {
  const placed = placeRects(HUD_LAYOUT, view.width, view.height);
  const chatLeft = placed.find((r) => r.id === "chat")?.left ?? 0;
  const dockLeft = placed.find((r) => r.id === "skill-dock")?.left ?? view.width;
  const maxW = Math.floor(Math.min(view.width * MAX_W_FRACTION, dockLeft - CHAT_DOCK_GAP - chatLeft));
  const maxH = Math.floor(view.height * MAX_H_FRACTION);
  return { maxW: Math.max(CHAT_MIN.w, maxW), maxH: Math.max(CHAT_MIN.h, maxH) };
}

const clamp = (v: number, lo: number, hi: number): number => Math.min(hi, Math.max(lo, Math.round(v)));

export function clampChatSize(size: ChatSize, view: View): ChatSize {
  const b = chatBounds(view);
  return { w: clamp(size.w, CHAT_MIN.w, b.maxW), h: clamp(size.h, CHAT_MIN.h, b.maxH) };
}

/** 从拖动开始时的尺寸算新尺寸：聊天框贴左下，往右拖变宽、往上拖变高。 */
export function resizeChat(start: ChatSize, edge: ChatEdge, delta: { readonly dx: number; readonly dy: number }, view: View): ChatSize {
  const w = edge === "top" ? start.w : start.w + delta.dx;
  const h = edge === "right" ? start.h : start.h - delta.dy;
  return clampChatSize({ w, h }, view);
}

export interface ChatSizeStore {
  load(): ChatSize | null;
  save(size: ChatSize): void;
}

function parse(text: string | null): ChatSize | null {
  if (text === null) return null;
  try {
    const raw: unknown = JSON.parse(text);
    if (typeof raw !== "object" || raw === null) return null;
    const { w, h } = raw as Record<string, unknown>;
    return typeof w === "number" && typeof h === "number" && Number.isFinite(w) && Number.isFinite(h) ? { w, h } : null;
  } catch {
    return null;
  }
}

/** 按角色存本地；存储不可用或内容损坏时当作没存过（聊天框尺寸只是便利）。 */
export function createChatSizeStore(storage: Pick<Storage, "getItem" | "setItem"> | null, roleId: string): ChatSizeStore {
  const name = `${STORAGE_PREFIX}${roleId}`;
  return {
    load() {
      try {
        return parse(storage?.getItem(name) ?? null);
      } catch {
        return null;
      }
    },
    save(size) {
      try {
        storage?.setItem(name, JSON.stringify(size));
      } catch {
        // 存不下就只在本次有效。
      }
    },
  };
}
