import { describe, expect, it } from "vitest";
import type { BagItem } from "./bag-model";
import { groupCooldown, withCooldowns } from "./bag-cooldown";

// 药品共享冷却（P2-A16、P2-C12）：冷却列表里键为 "group:" + 冷却组，按服务端绝对到期时刻算剩余。
const COOLDOWNS = new Map([["group:CONSUMABLE", { readyAtUnixMs: 1_012_300, totalMs: 30_000 }], ["qmj_a1", { readyAtUnixMs: 1_005_000, totalMs: 5000 }]]);

describe("物品冷却", () => {
  it("按 group: 前缀取冷却组的剩余，向上取整到 100 毫秒", () => {
    expect(groupCooldown(COOLDOWNS, "CONSUMABLE", 1_000_050)).toEqual({ leftMs: 12_300, totalMs: 30_000 });
  });

  it("到期、没有这个组、没有冷却组、不知道服务端时刻：没有冷却", () => {
    expect(groupCooldown(COOLDOWNS, "CONSUMABLE", 1_012_300)).toBeUndefined();
    expect(groupCooldown(COOLDOWNS, "OTHER", 1_000_000)).toBeUndefined();
    expect(groupCooldown(COOLDOWNS, "", 1_000_000)).toBeUndefined();
    expect(groupCooldown(COOLDOWNS, "CONSUMABLE", null)).toBeUndefined();
  });

  it("技能冷却（不带 group: 前缀）不会被当成物品冷却", () => {
    expect(groupCooldown(COOLDOWNS, "qmj_a1", 1_000_000)).toBeUndefined();
  });

  it("背包物品按冷却组挂上剩余冷却；没有冷却组或不在冷却的不变", () => {
    const base: BagItem = { instanceId: "a", name: "药", quality: null, category: "consumable", count: 2, bound: false, locked: false };
    const items = [{ ...base, cooldownGroup: "CONSUMABLE" }, { ...base, instanceId: "b" }];
    const out = withCooldowns(items, (g) => groupCooldown(COOLDOWNS, g, 1_000_000));
    expect(out[0]?.cooldown).toEqual({ leftMs: 12_300, totalMs: 30_000 });
    expect(out[1]).toBe(items[1]);
  });
});
