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

describe("每帧的服务端 Unix 时间（P1-S07 server_time_unix_ms）", () => {
  it("实际 tick 比名义频率慢时，只按 tick 推算会跑到服务端前面；按每帧 Unix 时间校正后 unixAt 跟着真实服务端时间", () => {
    const c = createServerClock(50);
    c.reset(ANCHOR);
    // 名义 20Hz，实际每 tick 60ms：10 秒后 tick 只走了 166 个，服务端真实时间才过 10 秒。
    for (let i = 1; i <= 166; i += 1) {
      const local = 1000 + i * 60;
      c.observe(100 + i, local);
      c.observeUnix(1_000_000 + i * 60, local);
    }
    const local = 1000 + 166 * 60;
    expect(Math.abs(c.unixAt(local) - (1_000_000 + 166 * 60))).toBeLessThanOrEqual(5);
  });

  it("只有 tick、没有 Unix 时间（旧服务端）时照旧按 tick 推算", () => {
    const c = createServerClock(50);
    c.reset(ANCHOR);
    c.observe(110, 1500);
    expect(c.unixAt(1500)).toBe(1_000_500);
  });

  it("Unix 样本同样只立即采纳更早的（低延迟）样本，抖动只缓慢跟随", () => {
    const c = createServerClock(50);
    c.reset(ANCHOR);
    c.observeUnix(1_000_100, 1150); // 晚到 50ms
    expect(c.unixAt(1150)).toBeGreaterThan(1_000_100);
    expect(c.unixAt(1150)).toBeLessThanOrEqual(1_000_150);
  });
});
