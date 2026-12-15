import { describe, expect, it } from "vitest";
import { addGains, visibleGains, type GainToast } from "./pickup-toasts";

const TTL = 2000;
const MAX = 3;
const g = (name: string, count = 1, quality: "fan" | "ling" = "fan") => ({ name, quality, count });

describe("拾取提示（总指挥 2026-12-14：技能栏上方，品质色，约 2 秒淡出，最多 3 行，连续同物合并 ×N）", () => {
  it("新获得加在末尾，带到期时刻", () => {
    expect(addGains([], [g("青石砂")], 100, TTL, MAX)).toEqual([{ id: 1, name: "青石砂", quality: "fan", count: 1, untilMs: 2100 }]);
  });

  it("与最后一行同名同品质：合并数量并刷新到期", () => {
    const a = addGains([], [g("青石砂")], 100, TTL, MAX);
    const b = addGains(a, [g("青石砂", 2)], 900, TTL, MAX);
    expect(b).toEqual([{ id: 1, name: "青石砂", quality: "fan", count: 3, untilMs: 2900 }]);
  });

  it("不同的东西另起一行；最多 3 行，挤掉最早的", () => {
    let list: readonly GainToast[] = [];
    for (const n of ["甲", "乙", "丙", "丁"]) list = addGains(list, [g(n)], 0, TTL, MAX);
    expect(list.map((t) => t.name)).toEqual(["乙", "丙", "丁"]);
    expect(new Set(list.map((t) => t.id)).size).toBe(3);
  });

  it("同名不同品质不合并", () => {
    const list = addGains(addGains([], [g("护腕", 1, "fan")], 0, TTL, MAX), [g("护腕", 1, "ling")], 0, TTL, MAX);
    expect(list).toHaveLength(2);
  });

  it("到期的不再显示", () => {
    const list = addGains([], [g("甲")], 0, TTL, MAX);
    expect(visibleGains(list, 1999)).toHaveLength(1);
    expect(visibleGains(list, 2000)).toHaveLength(0);
  });
});
