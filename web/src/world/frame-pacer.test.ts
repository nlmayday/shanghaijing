import { describe, expect, it } from "vitest";
import { createFramePacer } from "./frame-pacer";

// 跑动卡顿（总指挥 2026-12-02）：PixiJS 自带的帧率上限把帧间隔截成整毫秒再比较，60 Hz 屏幕上设 60 帧上限会周期性丢一帧
// （约每 0.7 秒一次“停一帧再走两步”）。改为按屏幕刷新对齐：量出刷新间隔，每 N 次刷新跑一次世界，帧间隔始终均匀。

/** 模拟 hz 赫兹屏幕的 requestAnimationFrame 时间戳（带 ±0.05 毫秒的抖动），返回实际跑了世界的时间戳。 */
function run(hz: number, cap: number, seconds = 4): number[] {
  const pacer = createFramePacer();
  pacer.setCap(cap);
  const ran: number[] = [];
  let t = 1000;
  for (let i = 0; i < hz * seconds; i += 1) {
    t += 1000 / hz + (i % 3 === 0 ? 0.05 : -0.03);
    if (pacer.shouldRun(t)) ran.push(t);
  }
  return ran;
}

/** 预热后（量刷新间隔用的头 0.5 秒之后）各帧间隔取整到毫秒的种类。 */
function intervals(ran: readonly number[]): number[] {
  const steady = ran.filter((t) => t > 1600);
  return [...new Set(steady.slice(1).map((t, i) => Math.round(t - (steady[i] as number))))].sort((a, b) => a - b);
}

describe("帧率上限按屏幕刷新对齐", () => {
  it("60 Hz 屏幕、上限 60：每次刷新都跑，一帧不丢", () => {
    const ran = run(60, 60);
    expect(ran.length).toBeGreaterThanOrEqual(60 * 4 - 1);
    expect(intervals(ran)).toEqual([17]);
  });

  it("120 Hz 屏幕、上限 60：隔一次刷新跑一次，间隔均匀", () => {
    expect(intervals(run(120, 60))).toEqual([17]);
  });

  it("144 Hz 屏幕、上限 60：每两次刷新跑一次（72 帧），不忽快忽慢", () => {
    expect(intervals(run(144, 60))).toEqual([14]);
  });

  it("60 Hz 屏幕、上限 30：每两次刷新跑一次", () => {
    expect(intervals(run(60, 30))).toEqual([33]);
  });

  it("75 Hz 屏幕、上限 60：每次刷新都跑（宁可略超上限也不跳帧）", () => {
    expect(intervals(run(75, 60))).toEqual([13]);
  });

  it("上限为 0 表示不限：每次刷新都跑", () => {
    expect(intervals(run(144, 0))).toEqual([7]);
  });

  it("页面切回前台后的长间隔不会把刷新间隔量歪", () => {
    const pacer = createFramePacer();
    pacer.setCap(60);
    let t = 0;
    for (let i = 0; i < 60; i += 1) pacer.shouldRun((t += 1000 / 60));
    t += 5000;
    pacer.shouldRun(t);
    let ran = 0;
    for (let i = 0; i < 60; i += 1) if (pacer.shouldRun((t += 1000 / 60))) ran += 1;
    expect(ran).toBe(60);
  });
});
