// 任务交互点光圈的外观（总指挥 2026-12-26）：呼吸、F 键范围内亮一档、关动效时静态、小光粒往上飘。
import { describe, expect, it } from "vitest";
import config from "./interact-ring-config.json";
import { INTERACT_NEAR_M } from "../interact/interact-model";
import { pillarHalfWidth, pillarLook, pillarProfile, RING_RADIUS_M, ringLook, ringParticles } from "./interact-ring";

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
      expect(Math.abs(p.dxM)).toBeLessThanOrEqual(config.pillarWidthM / 2);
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

// 总指挥 2026-12-26 第二版：原来的圈只有人脚大、被人物挡住，远处看不见。圈与 F 键范围一样大，平时就够亮；
// 中心加一人高的淡金色光柱，光粒沿光柱往上飘；进入范围整体再亮一档；关动效时圈与光柱都在，只是不动。
describe("第二版：远处一眼能看到", () => {
  it("光圈半径就是 F 键范围", () => {
    expect(RING_RADIUS_M).toBe(INTERACT_NEAR_M);
  });

  it("平时最暗的时候透明度也不低于 0.6", () => {
    for (const t of [0, 300, 900, 1500]) expect(ringLook(t, false, true).alpha).toBeGreaterThanOrEqual(0.6);
    expect(ringLook(0, false, false).alpha).toBeGreaterThanOrEqual(0.6);
  });

  it("进入范围：外圈加一道光晕，范围外没有", () => {
    expect(ringLook(0, false, true).glow).toBe(0);
    expect(ringLook(0, true, true).glow).toBeGreaterThan(0);
    expect(ringLook(0, true, false).glow).toBeGreaterThan(0);
  });

  it("光柱：约一人高；平时就有，范围内更亮；关动效时也在且不随时间变", () => {
    expect(config.pillarHeightM).toBeGreaterThanOrEqual(1.5);
    expect(config.pillarHeightM).toBeLessThanOrEqual(2.2);
    expect(pillarLook(0, false, true)).toBeGreaterThan(0.3);
    for (const t of [0, 700]) expect(pillarLook(t, true, true)).toBeGreaterThan(pillarLook(t, false, true));
    expect(pillarLook(0, false, false)).toBeGreaterThan(0.3);
    expect(pillarLook(0, false, false)).toBe(pillarLook(999, false, false));
  });

  it("光粒沿光柱上升：水平偏移不出光柱，最高到光柱顶", () => {
    expect(config.particleRiseM).toBe(config.pillarHeightM);
    for (const p of ringParticles(800, true)) expect(Math.abs(p.dxM)).toBeLessThanOrEqual(config.pillarWidthM / 2);
  });
});

// 总指挥 2026-12-26：光柱两侧不要硬边。横向中间亮、两边淡到透明；越往上越窄。
describe("pillarProfile / pillarHalfWidth", () => {
  it("横向：正中为 1，边缘为 0，越往外越淡", () => {
    expect(pillarProfile(0)).toBe(1);
    expect(pillarProfile(1)).toBe(0);
    expect(pillarProfile(0.3)).toBeGreaterThan(pillarProfile(0.6));
    expect(pillarProfile(0.6)).toBeGreaterThan(pillarProfile(0.9));
  });

  it("纵向：柱顶比柱底窄", () => {
    expect(pillarHalfWidth(1, 10)).toBeLessThan(pillarHalfWidth(0, 10));
    expect(pillarHalfWidth(1, 10)).toBeGreaterThan(0);
  });
});
