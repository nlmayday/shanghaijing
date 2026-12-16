// 聊天框尺寸状态（窗口规格 9）：读角色存过的值，浏览器窗口变化时夹回合法范围；拖动中只改内存，松手才存。
import { useEffect, useState } from "react";
import { clampChatSize, type ChatSize, type ChatSizeStore } from "./chat-size";
import { rectById } from "./hud-layout";

const viewport = (): { width: number; height: number } => ({ width: window.innerWidth, height: window.innerHeight });

export interface ChatSizeState {
  /** 玩家调过的尺寸；没调过为 undefined，聊天框按默认布局。 */
  readonly custom: ChatSize | undefined;
  /** 拖动起点用的当前尺寸（没调过时取默认布局）。 */
  readonly current: ChatSize;
  readonly set: (size: ChatSize) => void;
  readonly commit: (size: ChatSize) => void;
}

export function useChatSize(store: ChatSizeStore | undefined): ChatSizeState {
  const [saved, setSaved] = useState<ChatSize | undefined>(() => store?.load() ?? undefined);
  const [view, setView] = useState(viewport);
  useEffect(() => {
    const onResize = (): void => setView(viewport());
    window.addEventListener("resize", onResize);
    return () => window.removeEventListener("resize", onResize);
  }, []);
  const custom = saved === undefined ? undefined : clampChatSize(saved, view);
  const base = rectById("chat");
  return {
    custom,
    current: custom ?? clampChatSize({ w: base.w, h: base.h }, view),
    set: setSaved,
    commit: (size) => {
      setSaved(size);
      store?.save(size);
    },
  };
}
