import { describe, expect, it } from "vitest";
import config from "./fx-config.json";
import { flashPose, hitReactPose, projectilePose, zonePose } from "./anim";

describe("flashPose", () => {
  it("grows and fades, and ends at the configured duration", () => {
    const start = flashPose(0, config.flashMs);
    const mid = flashPose(config.flashMs / 2, config.flashMs);
    expect(start).not.toBeNull();
    expect(mid?.alpha).toBeLessThan(start?.alpha ?? 0);
    expect(mid?.scale).toBeGreaterThan(start?.scale ?? 1);
    expect(flashPose(config.flashMs, config.flashMs)).toBeNull();
  });
});

describe("projectilePose", () => {
  it("moves from 0 to 1 along the path and ends", () => {
    expect(projectilePose(0, 200)?.t).toBe(0);
    expect(projectilePose(100, 200)?.t).toBeCloseTo(0.5);
    expect(projectilePose(200, 200)).toBeNull();
  });
});

describe("zonePose", () => {
  it("pulses while alive and fades at the end of the duration", () => {
    const a = zonePose(0, 3000);
    const b = zonePose(config.zonePulseMs / 2, 3000);
    expect(a?.pulse).not.toBe(b?.pulse);
    const late = zonePose(2990, 3000);
    expect(late?.alpha).toBeLessThan(a?.alpha ?? 0);
    expect(zonePose(3000, 3000)).toBeNull();
  });
});

describe("hitReactPose", () => {
  it("flashes white at the start and fades to nothing", () => {
    const p0 = hitReactPose(0, "light");
    expect(p0?.white).toBeGreaterThan(0.5);
    const p1 = hitReactPose(config.hitReact.light.whiteMs - 1, "light");
    expect(p1?.white ?? 0).toBeLessThan(p0?.white ?? 0);
  });

  it("shakes within the configured amplitude and stops", () => {
    let max = 0;
    for (let t = 0; t < config.hitReact.heavy.shakeMs; t += 5) max = Math.max(max, Math.abs(hitReactPose(t, "heavy")?.dxPx ?? 0));
    expect(max).toBeGreaterThan(0);
    expect(max).toBeLessThanOrEqual(config.hitReact.heavy.shakePx);
    expect(hitReactPose(Math.max(config.hitReact.heavy.shakeMs, config.hitReact.heavy.whiteMs), "heavy")).toBeNull();
  });

  it("is stronger for heavy than for light", () => {
    expect(config.hitReact.heavy.shakePx).toBeGreaterThan(config.hitReact.light.shakePx);
    expect(config.hitReact.heavy.whiteMs).toBeGreaterThanOrEqual(config.hitReact.light.whiteMs);
  });
});
