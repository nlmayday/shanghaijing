// HUD 布局编辑的状态（UI-SET-002）：saved 是本机保存的布局，shown 是 HUD 现在显示的（编辑中为预览），editing 为是否在编辑模式。
// 只存本机（同步未开放）。
import { loadHudLayout, saveHudLayout, type HudLayoutEdits, type HudLayoutStorage } from "../app/panels/hud/layout-edit";

export interface HudLayoutState {
  readonly shown: HudLayoutEdits;
  readonly saved: HudLayoutEdits;
  readonly editing: boolean;
}

export interface HudLayoutStore {
  get(): HudLayoutState;
  subscribe(listener: () => void): () => void;
  startEdit(): void;
  preview(edits: HudLayoutEdits): void;
  save(edits: HudLayoutEdits): void;
  cancel(): void;
}

export function createHudLayoutStore(storage: HudLayoutStorage): HudLayoutStore {
  const saved = loadHudLayout(storage);
  let state: HudLayoutState = { shown: saved, saved, editing: false };
  const listeners = new Set<() => void>();
  const set = (next: HudLayoutState): void => {
    state = next;
    for (const l of listeners) l();
  };
  return {
    get: () => state,
    subscribe(listener) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    startEdit: () => set({ ...state, editing: true }),
    preview(edits) {
      if (state.editing) set({ ...state, shown: edits });
    },
    save(edits) {
      saveHudLayout(storage, edits);
      set({ shown: edits, saved: edits, editing: false });
    },
    cancel: () => set({ ...state, shown: state.saved, editing: false }),
  };
}
