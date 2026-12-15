import { describe, expect, it } from "vitest";
import { createResolutionGovernor, initialResolution, type ResolutionConfig } from "./render-resolution";

const CFG: ResolutionConfig = { highMax: 1.5, standard: 1, downgradeBelowFps: 50, downgradeAfterMs: 3000, ignoreGapMs: 100 };

/** 按固定帧间隔喂 rAF 时间戳，返回第一次要求换分辨率时的值和时刻。 */
function feed(g: ReturnType<typeof createResolutionGovernor>, start: number, frameMs: number, durationMs: number): { at: number; res: number } | null {
  for (let t = start; t <= start + durationMs; t += frameMs) {
    const r = g.sample(t);
    if (r !== null) return { at: t, res: r };
  }
  return null;
}

describe("渲染分辨率", () => {
  it("初值：自动与高都取设备像素比，上限 1.5；标准固定 1；像素比低于 1 时按 1", () => {
    expect(initialResolution("auto", 2, CFG)).toBe(1.5);
    expect(initialResolution("high", 3, CFG)).toBe(1.5);
    expect(initialResolution("auto", 1.25, CFG)).toBe(1.25);
    expect(initialResolution("standard", 2, CFG)).toBe(1);
    expect(initialResolution("auto", 0, CFG)).toBe(1);
  });

  it("自动：连续 3 秒低于 50 帧就降到 1，只降一次，帧率恢复后不升回", () => {
    const g = createResolutionGovernor("auto", 2, CFG);
    const down = feed(g, 0, 25, 10_000); // 40 帧
    expect(down?.res).toBe(1);
    expect(down?.at).toBeGreaterThanOrEqual(3000);
    expect(down?.at).toBeLessThanOrEqual(4100);
    expect(feed(g, 20_000, 1000 / 60, 10_000)).toBeNull();
    expect(feed(g, 40_000, 25, 10_000)).toBeNull();
  });

  it("自动：短暂掉帧（不到 3 秒）不降；60 帧不降", () => {
    const g = createResolutionGovernor("auto", 2, CFG);
    expect(feed(g, 0, 25, 2000)).toBeNull();
    expect(feed(g, 2000, 1000 / 60, 3000)).toBeNull();
    expect(feed(g, 5000, 25, 2000)).toBeNull();
    expect(feed(g, 7000, 1000 / 60, 10_000)).toBeNull();
  });

  it("切后台、加载卡顿这类超长间隔不算低帧率", () => {
    const g = createResolutionGovernor("auto", 2, CFG);
    expect(feed(g, 0, 500, 10_000)).toBeNull();
  });

  it("高、标准不自动降；本来就是 1 的自动也不再降", () => {
    expect(feed(createResolutionGovernor("high", 2, CFG), 0, 25, 10_000)).toBeNull();
    expect(feed(createResolutionGovernor("standard", 2, CFG), 0, 25, 10_000)).toBeNull();
    expect(feed(createResolutionGovernor("auto", 1, CFG), 0, 25, 10_000)).toBeNull();
  });
});
