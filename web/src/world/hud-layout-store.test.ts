// HUD 布局编辑的状态（UI-SET-002）：已保存的布局从本机读；编辑中显示预览；保存写本机并结束编辑；取消恢复已保存的布局。
import { describe, expect, it, vi } from "vitest";
import { createHudLayoutStore } from "./hud-layout-store";

const memory = (): Storage => {
  const m = new Map<string, string>();
  return { getItem: (k) => m.get(k) ?? null, setItem: (k, v) => void m.set(k, v), removeItem: (k) => void m.delete(k), clear: () => m.clear(), key: () => null, length: 0 };
};

describe("HUD 布局状态", () => {
  it("启动时读本机保存的布局；没存过为默认", () => {
    const s = memory();
    expect(createHudLayoutStore(s).get()).toEqual({ shown: {}, saved: {}, editing: false });
    s.setItem("shj.hud-layout.v1", JSON.stringify({ target: { dx: 16, dy: 8, scale: 1 } }));
    expect(createHudLayoutStore(s).get().shown).toEqual({ target: { dx: 16, dy: 8, scale: 1 } });
  });

  it("编辑中预览改 HUD；取消回到已保存；保存写本机并结束编辑", () => {
    const s = memory();
    const store = createHudLayoutStore(s);
    const listener = vi.fn();
    store.subscribe(listener);
    store.startEdit();
    expect(store.get().editing).toBe(true);
    store.preview({ minimap: { dx: -16, dy: 0, scale: 1 } });
    expect(store.get().shown).toEqual({ minimap: { dx: -16, dy: 0, scale: 1 } });
    store.cancel();
    expect(store.get()).toEqual({ shown: {}, saved: {}, editing: false });
    store.startEdit();
    store.save({ hotbar: { dx: 0, dy: 0, scale: 0.9 } });
    expect(store.get()).toEqual({ shown: { hotbar: { dx: 0, dy: 0, scale: 0.9 } }, saved: { hotbar: { dx: 0, dy: 0, scale: 0.9 } }, editing: false });
    expect(createHudLayoutStore(s).get().saved).toEqual({ hotbar: { dx: 0, dy: 0, scale: 0.9 } });
    expect(listener).toHaveBeenCalled();
  });

  it("不在编辑时的预览不生效", () => {
    const store = createHudLayoutStore(memory());
    store.preview({ minimap: { dx: -16, dy: 0, scale: 1 } });
    expect(store.get().shown).toEqual({});
  });
});
