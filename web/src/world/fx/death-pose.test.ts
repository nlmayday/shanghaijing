// 怪物死亡表现（总指挥 2026-12-26 手感裁定③）：还没有死亡动作帧，先用程序做——朝背离击杀者的一侧倒下，再淡出，
// 总时长 0.4–0.6 秒（配置）。只影响画面；生死照旧只来自服务端。
import { describe, expect, it } from "vitest";
import { deathPose, DEATH_FEEL } from "./death-pose";

describe("怪物死亡：倒下再淡出", () => {
  it("总时长在 0.4–0.6 秒之间", () => {
    expect(DEATH_FEEL.totalMs).toBeGreaterThanOrEqual(400);
    expect(DEATH_FEEL.totalMs).toBeLessThanOrEqual(600);
  });

  it("开始时立着、不透明；倒下段结束时倒到最大角度；结束时完全透明并报告结束", () => {
    expect(deathPose(0, 1)).toEqual({ tilt: 0, alpha: 1, done: false });
    const fallen = deathPose(DEATH_FEEL.fallMs, 1);
    expect(fallen.tilt).toBeCloseTo(DEATH_FEEL.fallTilt, 5);
    expect(fallen.alpha).toBe(1);
    expect(deathPose(DEATH_FEEL.totalMs, 1)).toEqual({ tilt: DEATH_FEEL.fallTilt, alpha: 0, done: true });
  });

  it("淡出段透明度单调下降；倒向由 side 决定（-1 向左，1 向右）", () => {
    const mid = (DEATH_FEEL.fallMs + DEATH_FEEL.totalMs) / 2;
    const a = deathPose(mid, 1).alpha;
    expect(a).toBeGreaterThan(0);
    expect(a).toBeLessThan(1);
    expect(deathPose(mid + 50, 1).alpha).toBeLessThan(a);
    expect(deathPose(DEATH_FEEL.fallMs, -1).tilt).toBeCloseTo(-DEATH_FEEL.fallTilt, 5);
  });
});
