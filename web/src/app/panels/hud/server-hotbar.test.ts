// P2-C17 / P2-B16：快捷栏布局按角色存服务端（HotbarView、HotbarWrite）。在途时显示刚提交的布局（本地预测，了结后回到服务端视图）；
// 迁移（总指挥 2026-12-26）：服务端从未写过（version 0）时把本地存的布局写上去一次，服务端已有就以服务端为准。
import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { HotbarViewSchema, type HotbarView } from "../../../gen/shj/v1/asset_pb";
import type { HotbarSlotInput } from "../../../state/asset/settings-commands";
import { createLocalHotbarStore, emptyLayout, withItemAt, type HotbarStorage } from "./hotbar-layout";
import { createServerHotbarStore } from "./server-hotbar";

function memory(init: Record<string, string> = {}): HotbarStorage & { readonly data: Map<string, string> } {
  const data = new Map(Object.entries(init));
  return { data, getItem: (k) => data.get(k) ?? null, setItem: (k, v) => void data.set(k, v) };
}

const skill = (bar: number, slot: number, skillId: string) => ({ bar, slot, entry: { case: "skillId" as const, value: skillId } });
const hotbarView = (version: bigint, slots: ReturnType<typeof skill>[] = [], barCount = 2, slotsPerBar = 10): HotbarView =>
  create(HotbarViewSchema, { version, slots, barCount, slotsPerBar });

function harness(storage = memory()) {
  let view: HotbarView | null = null;
  let busy = false;
  const listeners = new Set<() => void>();
  const sent: (readonly HotbarSlotInput[])[] = [];
  const store = createServerHotbarStore({
    view: () => view,
    subscribe: (l) => {
      listeners.add(l);
      return () => listeners.delete(l);
    },
    send: (slots) => {
      sent.push(slots);
      busy = true;
    },
    busy: () => busy,
    local: createLocalHotbarStore(storage, "r1"),
    storage,
    roleId: "r1",
  });
  const push = (v: HotbarView | null, settle = true): void => {
    view = v;
    if (settle) busy = false;
    listeners.forEach((l) => l());
  };
  return { store, push, sent, storage };
}

describe("快捷栏：服务端布局为准", () => {
  it("视图未到读本地；到了以后读服务端（栏数、每栏格数取视图）", () => {
    const { store, push } = harness();
    expect(store.load().slots).toEqual([]);
    push(hotbarView(3n, [skill(0, 1, "sk_a")], 2, 8));
    expect(store.load()).toEqual({ version: 3, barCount: 2, slotsPerBar: 8, slots: [{ bar: 0, slot: 1, entry: { kind: "skill", skillId: "sk_a" } }] });
    expect(store.load()).toBe(store.load());
  });

  it("保存：整份发 HotbarWrite（只列有内容的格），在途时显示刚提交的布局，了结后回到服务端视图", () => {
    const { store, push, sent } = harness();
    push(hotbarView(1n));
    const next = withItemAt(store.load(), "2", "it_pill");
    expect(store.save(next, 1).kind).toBe("ok");
    expect(sent).toEqual([[{ bar: 0, slot: 1, entry: { case: "itemTemplateId", value: "it_pill" } }]]);
    expect(store.load().slots).toEqual(next.slots);
    // 失败：视图没变，预测撤掉
    push(hotbarView(1n));
    expect(store.load().slots).toEqual([]);
  });

  it("在途时再改：基于刚提交的布局改（不丢前一次改动）", () => {
    const { store, push, sent } = harness();
    push(hotbarView(1n));
    store.save(withItemAt(store.load(), "1", "it_a"), 1);
    const second = withItemAt(store.load(), "2", "it_b");
    expect(store.save(second, store.load().version).kind).toBe("ok");
    expect(sent.at(-1)?.map((s) => s.entry.value)).toEqual(["it_a", "it_b"]);
  });

  it("期望版本不符：stale，带回当前布局；非法布局：invalid，不发", () => {
    const { store, push, sent } = harness();
    push(hotbarView(4n));
    expect(store.save(emptyLayout(), 2)).toEqual({ kind: "stale", layout: store.load() });
    const bad = { ...store.load(), slots: [{ bar: 5, slot: 0, entry: { kind: "skill" as const, skillId: "x" } }] };
    expect(store.save(bad, 4).kind).toBe("invalid");
    expect(sent).toEqual([]);
  });
});

describe("快捷栏：本地布局迁移到服务端（每个角色一次）", () => {
  const LOCAL = JSON.stringify({ version: 2, barCount: 2, slotsPerBar: 10, slots: [{ bar: 1, slot: 0, entry: { kind: "skill", skillId: "sk_q" } }] });

  it("服务端从未写过（version 0）：把本地布局写上去一次", () => {
    const { push, sent } = harness(memory({ "shj.hotbar.r1": LOCAL }));
    push(hotbarView(0n));
    expect(sent).toEqual([[{ bar: 1, slot: 0, entry: { case: "skillId", value: "sk_q" } }]]);
    push(hotbarView(0n));
    expect(sent).toHaveLength(1);
  });

  it("服务端已有布局：以服务端为准，不上传，之后也不再迁移", () => {
    const storage = memory({ "shj.hotbar.r1": LOCAL });
    const first = harness(storage);
    first.push(hotbarView(5n, [skill(0, 0, "sk_s")]));
    expect(first.sent).toEqual([]);
    const again = harness(storage);
    again.push(hotbarView(0n));
    expect(again.sent).toEqual([]);
  });

  it("本地没有布局：不上传", () => {
    const { push, sent } = harness();
    push(hotbarView(0n));
    expect(sent).toEqual([]);
  });
});
