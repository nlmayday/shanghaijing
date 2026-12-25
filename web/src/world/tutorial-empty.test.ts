import { describe, expect, it } from "vitest";
import type { LootListView } from "../app/panels/loot/LootList";
import { emptyHudOf } from "./tutorial-empty";

// 总指挥 2026-12-26：教学高亮只框有内容的元素。目标框没有目标、拾取列表没有掉落也没有提示时算空着。
const drop = { dropId: "d1", expiresAtMs: 10_000 } as unknown as Extract<LootListView, { phase: "ready" }>["drops"][number];
const ready = (drops: readonly (typeof drop)[], notices = 0): LootListView => ({ phase: "ready", drops, bagFull: false, pending: [], notices: Array.from({ length: notices }, () => ({}) as never) });

describe("教学高亮：哪些 HUD 元素空着", () => {
  it("目标框：没有选中目标时空着，有目标时不空", () => {
    expect(emptyHudOf({ hasTarget: false, loot: null, nowMs: 0 })("target")).toBe(true);
    expect(emptyHudOf({ hasTarget: true, loot: null, nowMs: 0 })("target")).toBe(false);
  });

  it("拾取列表：没有源、没有掉落也没有提示、掉落都已过期时空着；有掉落或提示时不空", () => {
    expect(emptyHudOf({ hasTarget: true, loot: null, nowMs: 0 })("loot")).toBe(true);
    expect(emptyHudOf({ hasTarget: true, loot: ready([]), nowMs: 0 })("loot")).toBe(true);
    expect(emptyHudOf({ hasTarget: true, loot: ready([drop]), nowMs: 20_000 })("loot")).toBe(true);
    expect(emptyHudOf({ hasTarget: true, loot: ready([drop]), nowMs: 0 })("loot")).toBe(false);
    expect(emptyHudOf({ hasTarget: true, loot: ready([], 1), nowMs: 0 })("loot")).toBe(false);
  });

  it("其他元素一直有内容", () => {
    const empty = emptyHudOf({ hasTarget: false, loot: null, nowMs: 0 });
    expect(empty("skill-basic")).toBe(false);
    expect(empty("bag")).toBe(false);
  });
});
