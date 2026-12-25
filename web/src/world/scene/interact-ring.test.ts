// 任务交互点光圈的外观（总指挥 2026-12-26）：呼吸、F 键范围内亮一档、关动效时静态、小光粒往上飘。
import { describe, expect, it } from "vitest";
import config from "./interact-ring-config.json";
import { ringLook, ringParticles } from "./interact-ring";

describe("ringLook", () => {
  it("呼吸：一个周期里透明度与大小在配置的上下限之间变化", () => {
    const looks = [0, 0.25, 0.5, 0.75].map((f) => ringLook(f * config.breathePeriodMs, false, true));
    const alphas = looks.map((l) => l.alpha);
    expect(Math.max(...alphas) - Math.min(...alphas)).toBeGreaterThan(0.2);
    for (const l of looks) {
      expect(l.alpha).toBeGreaterThanOrEqual(config.alphaMin - 1e-9);
      expect(l.alpha).toBeLessThanOrEqual(config.alphaMax + 1e-9);
      expect(l.scale).toBeGreaterThanOrEqual(config.scaleMin - 1e-9);
      expect(l.scale).toBeLessThanOrEqual(config.scaleMax + 1e-9);
    }
  });

  it("进入 F 键范围：同一时刻更亮，透明度不超过 1", () => {
    for (const t of [0, 400, 900]) {
      const far = ringLook(t, false, true);
      const near = ringLook(t, true, true);
      expect(near.alpha).toBeGreaterThan(far.alpha);
      expect(near.alpha).toBeLessThanOrEqual(1);
    }
  });

  it("关动效：不随时间变化，大小为 1；范围内仍亮一档", () => {
    expect(ringLook(0, false, false)).toEqual(ringLook(1234, false, false));
    expect(ringLook(0, false, false).scale).toBe(1);
    expect(ringLook(0, true, false).alpha).toBeGreaterThan(ringLook(0, false, false).alpha);
  });
});

describe("ringParticles", () => {
  it("开动效：配置个数的光粒，高度在 0 到上升高度之间，越高越淡", () => {
    const ps = ringParticles(500, true);
    expect(ps).toHaveLength(config.particles);
    for (const p of ps) {
      expect(p.riseM).toBeGreaterThanOrEqual(0);
      expect(p.riseM).toBeLessThanOrEqual(config.particleRiseM);
      expect(Math.abs(p.dxM)).toBeLessThanOrEqual(config.particleSpreadM);
      expect(p.alpha).toBeGreaterThanOrEqual(0);
      expect(p.alpha).toBeLessThanOrEqual(1);
    }
    const low = ps.reduce((a, b) => (a.riseM < b.riseM ? a : b));
    const high = ps.reduce((a, b) => (a.riseM > b.riseM ? a : b));
    expect(high.alpha).toBeLessThan(low.alpha);
  });

  it("随时间往上飘（同一颗光粒稍后更高，周期内）", () => {
    const a = ringParticles(100, true)[0]!;
    const b = ringParticles(300, true)[0]!;
    expect(b.riseM).toBeGreaterThan(a.riseM);
  });

  it("关动效：没有光粒", () => {
    expect(ringParticles(500, false)).toEqual([]);
  });
});
