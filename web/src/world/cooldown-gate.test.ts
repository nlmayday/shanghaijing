import { describe, expect, it } from "vitest";
import { onCooldown } from "./cooldown-gate";

const cds = new Map([["qmj_a0", { readyAtUnixMs: 10_000, totalMs: 800 }]]);

describe("连续普攻按服务端冷却节奏（P1-C18）", () => {
  it("冷却未到不重发；到了就可以发", () => {
    expect(onCooldown(cds, "qmj_a0", 9_500)).toBe(true);
    expect(onCooldown(cds, "qmj_a0", 10_000)).toBe(false);
  });

  it("没有冷却记录或服务端时间未知（0）时不拦", () => {
    expect(onCooldown(cds, "qmj_a1", 9_500)).toBe(false);
    expect(onCooldown(cds, "qmj_a0", 0)).toBe(false);
  });
});
