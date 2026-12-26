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
  /** 已保存布局的合法性检查（懒加载 layout-check）做完时完成；不合法已回到默认。 */
  readonly checked: Promise<void>;
}

export function createHudLayoutStore(storage: HudLayoutStorage): HudLayoutStore {
  const saved = loadHudLayout(storage);
  let state: HudLayoutState = { shown: saved, saved, editing: false };
  const listeners = new Set<() => void>();
  const set = (next: HudLayoutState): void => {
    state = next;
    for (const l of listeners) l();
  };
  // 合法性检查不进世界包：懒加载后再查，换了 HUD 版本后会重叠或进中央的布局回到默认（编辑中的不动）。
  const checked = import("../app/panels/hud/layout-check")
    .then(({ layoutProblems }) => {
      if (!state.editing && layoutProblems(state.saved).length > 0) set({ shown: {}, saved: {}, editing: false });
    })
    // 检查分包加载失败（断网等）：保留已存布局，它保存时已在编辑器里查过。
    .catch(() => undefined);
  return {
    checked,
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
