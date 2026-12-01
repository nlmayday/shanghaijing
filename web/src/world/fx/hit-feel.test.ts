import { describe, expect, it } from "vitest";
import config from "./fx-config.json";
import { createHitstopClock, hitFeel, knockbackPose, shakeOffset } from "./hit-feel";

const feel = config.feel;

describe("打击感参数选择", () => {
  it("重档顿帧、后仰都比轻档大", () => {
    const light = hitFeel("light", false, true);
    const heavy = hitFeel("heavy", false, true);
    expect(heavy.hitstopMs).toBeGreaterThan(light.hitstopMs);
    expect(heavy.knockbackPx).toBeGreaterThan(light.knockbackPx);
    expect(heavy.tiltRad).toBeGreaterThan(light.tiltRad);
  });

  it("顿帧只在自己参与（打人或被打）时有；震屏只在自己参与的暴击", () => {
    expect(hitFeel("light", false, false).hitstopMs).toBe(0);
    expect(hitFeel("heavy", true, false).shakePx).toBe(0);
    expect(hitFeel("light", false, true).shakePx).toBe(0);
    expect(hitFeel("light", true, true).shakePx).toBe(feel.critShake.px);
    expect(hitFeel("light", false, true).hitstopMs).toBe(feel.light.hitstopMs);
  });

  it("顿帧几十毫秒，不超过上限", () => {
    for (const tier of ["light", "heavy"] as const) {
      const ms = hitFeel(tier, true, true).hitstopMs;
      expect(ms).toBeGreaterThan(0);
      expect(ms).toBeLessThanOrEqual(feel.maxHitstopMs);
    }
  });
});

describe("顿帧时钟（只冻结表现层）", () => {
  it("冻结期间表现时间停住，之后追回真实时间，从不倒退", () => {
    const clock = createHitstopClock();
    expect(clock.at(0)).toBe(0);
    clock.freeze(100, 60);
    expect(clock.at(100)).toBe(100);
    expect(clock.at(130)).toBe(100);
    expect(clock.at(159)).toBe(100);
    let last = clock.at(160);
    for (let t = 176; t < 2000; t += 16) {
      const v = clock.at(t);
      expect(v).toBeGreaterThanOrEqual(last);
      last = v;
    }
    expect(clock.at(2000)).toBe(2000);
  });

  it("连续冻结不叠加超过上限", () => {
    const clock = createHitstopClock();
    clock.at(0);
    clock.freeze(0, 80);
    clock.freeze(10, 80);
    clock.freeze(20, 80);
    expect(clock.at(feel.maxHitstopMs + 1)).toBeGreaterThan(0);
  });
});

describe("震屏与受击后仰", () => {
  it("震屏幅度随时间衰减，到时结束", () => {
    const s = { px: 4, ms: 200, hz: 30 };
    const early = shakeOffset(5, s);
    expect(early).not.toBeNull();
    expect(Math.hypot(early?.dx ?? 0, early?.dy ?? 0)).toBeLessThanOrEqual(4);
    expect(shakeOffset(200, s)).toBeNull();
  });

  it("后仰先推开再回位，到时归零", () => {
    const f = hitFeel("heavy", false, true);
    const peak = knockbackPose(f.knockbackMs * 0.25, f);
    const late = knockbackPose(f.knockbackMs * 0.9, f);
    expect(peak?.push ?? 0).toBeGreaterThan(late?.push ?? 0);
    expect(peak?.push ?? 0).toBeLessThanOrEqual(f.knockbackPx);
    expect(knockbackPose(f.knockbackMs, f)).toBeNull();
    expect(knockbackPose(0, f)?.push).toBe(0);
  });
});
