// 键位存取（UI-SET-002）：账号设置同步开放之前先存这台电脑的浏览器本地存储（总指挥 2026-12-25，界面标“同步未开放”）。
// 存储不可用、内容损坏或写入失败时用内存，照常工作，不报错。
import { bindingsFrom, DEFAULT_BINDINGS, rebind, type KeyAction, type KeyBindings, type RebindResult } from "./keymap";

export const KEYMAP_STORAGE_KEY = "shj.settings.keymap";

export interface KeymapStore {
  readonly get: () => KeyBindings;
  readonly rebind: (action: KeyAction, code: string) => RebindResult;
  readonly reset: () => void;
  readonly subscribe: (listener: () => void) => () => void;
}

function load(storage: Pick<Storage, "getItem"> | null): KeyBindings {
  if (storage === null) return DEFAULT_BINDINGS;
  try {
    return bindingsFrom(JSON.parse(storage.getItem(KEYMAP_STORAGE_KEY) ?? "null"));
  } catch {
    return DEFAULT_BINDINGS;
  }
}

export function createKeymapStore(storage: Pick<Storage, "getItem" | "setItem"> | null): KeymapStore {
  let current = load(storage);
  const listeners = new Set<() => void>();
  const commit = (next: KeyBindings): void => {
    current = next;
    try {
      storage?.setItem(KEYMAP_STORAGE_KEY, JSON.stringify(next));
    } catch {
      // 写不进去（空间满、被禁用）：本次会话内仍按内存里的键位走。
    }
    listeners.forEach((l) => l());
  };
  return {
    get: () => current,
    rebind: (action, code) => {
      const r = rebind(current, action, code);
      if (r.ok && r.bindings !== current) commit(r.bindings);
      return r;
    },
    reset: () => commit(DEFAULT_BINDINGS),
    subscribe: (listener) => {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
  };
}
