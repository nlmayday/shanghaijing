import { describe, expect, it } from "vitest";
import { cellKeyOf, createLocalHotbarStore, emptyLayout, locateKey, validateLayout, withoutCell, withItemAt, type HotbarLayout, type HotbarStorage } from "./hotbar-layout";

const memory = (): HotbarStorage & { readonly data: Map<string, string> } => {
  const data = new Map<string, string>();
  return { data, getItem: (k) => data.get(k) ?? null, setItem: (k, v) => void data.set(k, v) };
};

describe("热键与格位", () => {
  it("第 0 排对应 1–0，第 1 排对应 Q–P", () => {
    expect(cellKeyOf(0, 0)).toBe("1");
    expect(cellKeyOf(0, 9)).toBe("0");
    expect(cellKeyOf(1, 0)).toBe("Q");
    expect(cellKeyOf(1, 9)).toBe("P");
    expect(cellKeyOf(2, 0)).toBeNull();
    expect(locateKey("E")).toEqual({ bar: 1, slot: 2 });
    expect(locateKey("5")).toEqual({ bar: 0, slot: 4 });
    expect(locateKey("Z")).toBeNull();
  });
});

describe("布局操作", () => {
  it("空布局版本 0，默认 2 排 × 10 格", () => {
    expect(emptyLayout()).toEqual({ version: 0, barCount: 2, slotsPerBar: 10, slots: [] });
  });
  it("放入与清除返回新对象，不改原布局，且保留其他格", () => {
    const a = emptyLayout();
    const b = withItemAt(a, "9", "item.hp_potion");
    expect(a.slots).toEqual([]);
    expect(b.slots).toEqual([{ bar: 0, slot: 8, entry: { kind: "item", itemTemplateId: "item.hp_potion" } }]);
    const c = withItemAt(b, "Q", "item.mp_potion");
    expect(c.slots).toHaveLength(2);
    const d = withItemAt(c, "9", "item.other");
    expect(d.slots.filter((s) => s.bar === 0 && s.slot === 8)).toHaveLength(1);
    expect(withoutCell(c, "9").slots).toEqual([{ bar: 1, slot: 0, entry: { kind: "item", itemTemplateId: "item.mp_potion" } }]);
  });
  it("校验：越界、重复、空模板都无效", () => {
    const base = emptyLayout();
    const item = { kind: "item", itemTemplateId: "x" } as const;
    expect(validateLayout({ ...base, slots: [{ bar: 2, slot: 0, entry: item }] })).toBe("invalid");
    expect(validateLayout({ ...base, slots: [{ bar: 0, slot: 10, entry: item }] })).toBe("invalid");
    expect(validateLayout({ ...base, slots: [{ bar: 0, slot: -1, entry: item }] })).toBe("invalid");
    expect(validateLayout({ ...base, slots: [{ bar: 0, slot: 1, entry: item }, { bar: 0, slot: 1, entry: item }] })).toBe("invalid");
    expect(validateLayout({ ...base, slots: [{ bar: 0, slot: 1, entry: { kind: "item", itemTemplateId: "" } }] })).toBe("invalid");
    expect(validateLayout({ ...base, slots: [{ bar: 0, slot: 1, entry: item }] })).toBe("ok");
  });
});

describe("本地存储", () => {
  it("保存成功版本加一；期望版本过期返回 stale 且不写入", () => {
    const store = createLocalHotbarStore(memory(), "r1");
    const ok = store.save(withItemAt(store.load(), "4", "t1"), 0);
    expect(ok.kind).toBe("ok");
    expect(store.load().version).toBe(1);
    const stale = store.save(withItemAt(store.load(), "5", "t2"), 0);
    expect(stale.kind).toBe("stale");
    expect(store.load().slots).toHaveLength(1);
  });
  it("非法布局被拒绝（invalid），版本不变", () => {
    const store = createLocalHotbarStore(memory(), "r1");
    const bad: HotbarLayout = { ...emptyLayout(), slots: [{ bar: 9, slot: 0, entry: { kind: "item", itemTemplateId: "t" } }] };
    expect(store.save(bad, 0).kind).toBe("invalid");
    expect(store.load().version).toBe(0);
  });
  it("按角色分开存，新实例读到已保存的内容", () => {
    const st = memory();
    const a = createLocalHotbarStore(st, "r1");
    a.save(withItemAt(a.load(), "4", "t1"), 0);
    expect(createLocalHotbarStore(st, "r1").load().slots).toHaveLength(1);
    expect(createLocalHotbarStore(st, "r2").load().slots).toHaveLength(0);
  });
  it("存储为空、损坏时退回空布局；存不下时留在内存", () => {
    expect(createLocalHotbarStore(null, "r").load()).toEqual(emptyLayout());
    const st = memory();
    st.data.set("shj.hotbar.r", "{oops");
    expect(createLocalHotbarStore(st, "r").load()).toEqual(emptyLayout());
    const full: HotbarStorage = {
      getItem: () => null,
      setItem: () => {
        throw new Error("quota");
      },
    };
    const s = createLocalHotbarStore(full, "r");
    expect(s.save(withItemAt(s.load(), "4", "t"), 0).kind).toBe("ok");
    expect(s.load().slots).toHaveLength(1);
  });
  it("通知订阅者，取消订阅后不再通知", () => {
    const store = createLocalHotbarStore(null, "r");
    let n = 0;
    const off = store.subscribe(() => {
      n += 1;
    });
    store.save(withItemAt(store.load(), "4", "t"), 0);
    off();
    store.save(withItemAt(store.load(), "5", "t"), 1);
    expect(n).toBe(1);
  });
});
