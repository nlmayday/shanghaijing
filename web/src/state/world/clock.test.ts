import { describe, expect, it } from "vitest";
import { createServerClock } from "./clock";

const ANCHOR = { tick: 100, unixMs: 1_000_000, localMs: 1000, tickHz: 20 };

describe("服务端时钟估计", () => {
  it("锚点处换算正确，之后按 tick 频率推进", () => {
    const c = createServerClock(50);
    c.reset(ANCHOR);
    expect(c.tickAt(1000)).toBe(100);
    expect(c.tickAt(1500)).toBe(110);
    expect(c.unixAt(1500)).toBe(1_000_500);
  });

  it("消息变快时立即采纳，变慢（抖动）时只缓慢跟随", () => {
    const c = createServerClock(50);
    c.reset(ANCHOR);
    c.observe(101, 1040); // 比预期早 10ms
    expect(c.tickAt(1040)).toBeCloseTo(101, 5);
    c.observe(102, 1200); // 晚了 60ms
    expect(c.tickAt(1200) - 104).toBeGreaterThan(-0.1);
    expect(c.tickAt(1200)).toBeLessThan(104.5); // 没有被一次抖动带跑
    expect(c.tickAt(1200)).toBeGreaterThan(103.9);
  });

  it("reset 之后不保留旧偏移", () => {
    const c = createServerClock(50);
    c.reset(ANCHOR);
    c.observe(101, 1040);
    c.reset({ tick: 5, unixMs: 2_000_000, localMs: 9000, tickHz: 20 });
    expect(c.tickAt(9000)).toBe(5);
    expect(c.unixAt(9000)).toBe(2_000_000);
  });
});
