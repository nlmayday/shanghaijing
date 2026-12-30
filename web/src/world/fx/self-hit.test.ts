// 受击主次（总指挥 2026-12-26 手感裁定⑤）：怪受击闪白加强；自己受击的闪白减弱，改由屏幕边缘的轻红晕提示。
import { describe, expect, it } from "vitest";
import config from "./fx-config.json";
import { isSelfHpHit, selfWhite } from "./self-hit";

describe("自己受击", () => {
  it("自己的闪白按配置比例减弱，比怪的轻；怪的不变", () => {
    expect(config.hitReact.selfWhiteScale).toBeGreaterThan(0);
    expect(config.hitReact.selfWhiteScale).toBeLessThan(0.5);
    expect(selfWhite(1, true)).toBeCloseTo(config.hitReact.selfWhiteScale, 9);
    expect(selfWhite(1, false)).toBe(1);
  });

  it("怪受击闪白：轻档到白色上限（总指挥 2026-12-30 由满白改为最多 35%）、持续 80–120 毫秒的抖动", () => {
    expect(config.hitReact.light.whitePeak).toBe(config.hitReact.whiteCap);
    expect(config.hitReact.light.shakeMs).toBeGreaterThanOrEqual(80);
    expect(config.hitReact.light.shakeMs).toBeLessThanOrEqual(120);
  });

  it("只有打到自己身上、扣了生命的才出红晕；护盾全吸、打别人不出", () => {
    expect(isSelfHpHit({ targetEntityId: 1n, hpDamage: 5n }, 1n)).toBe(true);
    expect(isSelfHpHit({ targetEntityId: 1n, hpDamage: 0n }, 1n)).toBe(false);
    expect(isSelfHpHit({ targetEntityId: 2n, hpDamage: 5n }, 1n)).toBe(false);
    expect(isSelfHpHit({ targetEntityId: 1n, hpDamage: 5n }, null)).toBe(false);
  });
});
