// 快捷栏的输入（P2-C17）：把背包拖来的物品放进格子，以及按键触发某格。
import { useEffect, useRef, useState, type DragEvent } from "react";
import { decodeItemDrag, ITEM_DRAG_TYPE, type ItemDragPayload } from "../../../ui/item-drag";
import { isTypingTarget } from "../panel-hotkeys";

type DropHandlers = Partial<Record<"onDragEnter" | "onDragOver" | "onDragLeave" | "onDrop", (e: DragEvent<HTMLElement>) => void>>;

const carriesItem = (e: DragEvent<HTMLElement>): boolean => Array.from(e.dataTransfer.types).includes(ITEM_DRAG_TYPE);

/**
 * 格子作为物品的放置目标：只响应带物品身份的拖动（背包内的格间移动不受影响）。
 * 放下时报告解析后的物品；数据损坏为 null，由调用方说明原因。
 */
export function useItemDrop(onDrop: (item: ItemDragPayload | null) => void): { readonly over: boolean; readonly handlers: DropHandlers } {
  const [over, setOver] = useState(false);
  const accept = (e: DragEvent<HTMLElement>): void => {
    if (!carriesItem(e)) return;
    e.preventDefault();
    setOver(true);
  };
  return {
    over,
    handlers: {
      onDragEnter: accept,
      onDragOver: accept,
      onDragLeave: () => setOver(false),
      onDrop: (e) => {
        if (!carriesItem(e)) return;
        e.preventDefault();
        setOver(false);
        onDrop(decodeItemDrag(e.dataTransfer.getData(ITEM_DRAG_TYPE)));
      },
    },
  };
}

/** 键盘事件的物理键码 → 栏上的键名（Digit4 → "4"，KeyQ → "Q"）；其他键为 null。 */
export function keyNameOfCode(code: string): string | null {
  const m = /^(?:Digit(\d)|Key([A-Z]))$/u.exec(code);
  return m === null ? null : (m[1] ?? m[2] ?? null);
}

const inDialog = (target: EventTarget | null): boolean => target instanceof HTMLElement && target.closest("[role='dialog'], .ui-window") !== null;

/** 按下某个有物品的格的键：触发 onPress。按住重复、带修饰键、在输入框或窗口里时不触发。 */
export function useHotbarKeys(keys: ReadonlySet<string>, onPress: (key: string) => void): void {
  const latest = useRef({ keys, onPress });
  latest.current = { keys, onPress };
  useEffect(() => {
    const onKey = (e: KeyboardEvent): void => {
      if (e.repeat || e.ctrlKey || e.altKey || e.metaKey || e.shiftKey || isTypingTarget(e.target) || inDialog(e.target)) return;
      const key = keyNameOfCode(e.code);
      if (key === null || !latest.current.keys.has(key)) return;
      e.preventDefault();
      latest.current.onPress(key);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);
}
