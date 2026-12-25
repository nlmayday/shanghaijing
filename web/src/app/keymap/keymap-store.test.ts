import { describe, expect, it, vi } from "vitest";
import { DEFAULT_BINDINGS } from "./keymap";
import { createKeymapStore, KEYMAP_STORAGE_KEY } from "./keymap-store";

const memory = (init: Record<string, string> = {}) => {
  const data = new Map(Object.entries(init));
  return { getItem: (k: string) => data.get(k) ?? null, setItem: (k: string, v: string) => void data.set(k, v), data };
};

describe("键位存取（本机，同步未开放）", () => {
  it("没存过用默认；改键后写本地存储并通知订阅者", () => {
    const s = memory();
    const store = createKeymapStore(s);
    expect(store.get()).toEqual(DEFAULT_BINDINGS);
    const fn = vi.fn();
    store.subscribe(fn);
    expect(store.rebind("attack", "KeyF")).toMatchObject({ ok: true });
    expect(store.get().attack).toEqual(["KeyF"]);
    expect(JSON.parse(s.data.get(KEYMAP_STORAGE_KEY) ?? "{}")).toMatchObject({ attack: ["KeyF"] });
    expect(fn).toHaveBeenCalledTimes(1);
    expect(createKeymapStore(s).get().attack).toEqual(["KeyF"]);
  });

  it("被拒的改键不写、不通知", () => {
    const s = memory();
    const store = createKeymapStore(s);
    const fn = vi.fn();
    store.subscribe(fn);
    expect(store.rebind("attack", "KeyW")).toEqual({ ok: false, reason: "reserved" });
    expect(s.data.size).toBe(0);
    expect(fn).not.toHaveBeenCalled();
  });

  it("恢复默认：清回默认键位；存储内容损坏或不可用时用默认，照常工作", () => {
    const s = memory({ [KEYMAP_STORAGE_KEY]: "{bad" });
    const store = createKeymapStore(s);
    expect(store.get()).toEqual(DEFAULT_BINDINGS);
    store.rebind("map", "F2");
    store.reset();
    expect(store.get()).toEqual(DEFAULT_BINDINGS);
    const none = createKeymapStore(null);
    expect(none.rebind("map", "F2")).toMatchObject({ ok: true });
    expect(none.get().map).toEqual(["F2"]);
  });

  it("写存储抛错（空间满、被禁用）时仍在内存里生效", () => {
    const store = createKeymapStore({ getItem: () => null, setItem: () => { throw new Error("quota"); } });
    expect(store.rebind("map", "F2")).toMatchObject({ ok: true });
    expect(store.get().map).toEqual(["F2"]);
  });
});
