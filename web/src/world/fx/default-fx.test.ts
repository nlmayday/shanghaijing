import { describe, expect, it } from "vitest";
import { createDefaultFx } from "./default-fx";
import config from "./fx-config.json";
import type { FxFlashSpec, FxProjectileSpec, FxStage, FxTelegraphSpec } from "./stage";
import type { FxCue } from "./types";

function recorder(): { stage: FxStage; telegraphs: FxTelegraphSpec[]; flashes: FxFlashSpec[]; shots: FxProjectileSpec[] } {
  const telegraphs: FxTelegraphSpec[] = [];
  const flashes: FxFlashSpec[] = [];
  const shots: FxProjectileSpec[] = [];
  return {
    telegraphs,
    flashes,
    shots,
    stage: { telegraph: (s) => telegraphs.push(s), flash: (s) => flashes.push(s), projectile: (s) => shots.push(s), effect: () => undefined },
  };
}

const cue = (over: Partial<FxCue>): FxCue => ({
  kind: "telegraph",
  key: "fx_telegraph_circle",
  sourceId: 1n,
  targetIds: [],
  serverTick: 10n,
  origin: { xMm: 1000, yMm: 2000 },
  facingMdeg: 90_000,
  durationMs: 800,
  area: { radiusMm: 2500 },
  ...over,
});

const without = (c: FxCue, field: "origin" | "area"): FxCue => Object.fromEntries(Object.entries(c).filter(([k]) => k !== field)) as unknown as FxCue;

describe("default presentation: telegraph", () => {
  it.each([
    ["fx_telegraph_circle", "circle"],
    ["fx_telegraph_sector", "sector"],
    ["fx_telegraph_line", "line"],
  ] as const)("%s draws a %s", (key, shape) => {
    const r = recorder();
    createDefaultFx().play(cue({ key }), r.stage);
    expect(r.telegraphs).toHaveLength(1);
    expect(r.telegraphs[0]?.shape).toBe(shape);
  });

  it("takes duration, size, facing and hostility from the cue", () => {
    const r = recorder();
    createDefaultFx().play(cue({ durationMs: 1200, area: { radiusMm: 3000 }, hostile: true, facingMdeg: 45_000 }), r.stage);
    expect(r.telegraphs[0]).toMatchObject({
      origin: { xMm: 1000, yMm: 2000 },
      durationMs: 1200,
      area: { radiusMm: 3000 },
      hostile: true,
      facingMdeg: 45_000,
      colorToken: null,
    });
  });

  it("passes the skill's colour token through instead of choosing its own", () => {
    const r = recorder();
    createDefaultFx().play(cue({ colorToken: "--world-boss" }), r.stage);
    expect(r.telegraphs[0]?.colorToken).toBe("--world-boss");
  });

  it("picks the shape from the geometry when the key is not a known telegraph entry", () => {
    const r = recorder();
    const fx = createDefaultFx();
    fx.play(cue({ key: "fx.unknown", area: { lengthMm: 6000, widthMm: 1000 } }), r.stage);
    fx.play(cue({ key: "fx.unknown", area: { radiusMm: 5000, angleMdeg: 90_000 } }), r.stage);
    fx.play(cue({ key: "fx.unknown", area: { radiusMm: 2000 } }), r.stage);
    expect(r.telegraphs.map((t) => t.shape)).toEqual(["line", "sector", "circle"]);
  });

  it("draws nothing without an origin", () => {
    const r = recorder();
    createDefaultFx().play(without(cue({}), "origin"), r.stage);
    expect(r.telegraphs).toHaveLength(0);
  });
});

describe("default presentation: cast and impact", () => {
  it("shows a projectile from the caster to the target point, duration by distance within bounds", () => {
    const r = recorder();
    createDefaultFx().play(cue({ kind: "cast", key: "fx.cast", targetPoint: { xMm: 11_000, yMm: 2000 } }), r.stage);
    expect(r.shots).toHaveLength(1);
    expect(r.shots[0]).toMatchObject({ from: { xMm: 1000, yMm: 2000 }, to: { xMm: 11_000, yMm: 2000 } });
    expect(r.shots[0]?.durationMs).toBe(10 * config.projectileMsPerMeter);
  });

  it("clamps projectile duration", () => {
    const r = recorder();
    createDefaultFx().play(cue({ kind: "cast", targetPoint: { xMm: 1_001_000, yMm: 2000 } }), r.stage);
    createDefaultFx().play(cue({ kind: "cast", targetPoint: { xMm: 1010, yMm: 2000 } }), r.stage);
    expect(r.shots.map((s) => s.durationMs)).toEqual([config.projectileMaxMs, config.projectileMinMs]);
  });

  it("does nothing for a cast without a target point", () => {
    const r = recorder();
    createDefaultFx().play(cue({ kind: "cast" }), r.stage);
    expect(r.shots).toHaveLength(0);
    expect(r.telegraphs).toHaveLength(0);
  });

  it("flashes the area at an impact, sized from the cue or the default", () => {
    const r = recorder();
    const fx = createDefaultFx();
    fx.play(cue({ kind: "impact", key: "fx.hit", area: { radiusMm: 2500 } }), r.stage);
    fx.play(without(cue({ kind: "impact", key: "fx.hit" }), "area"), r.stage);
    expect(r.flashes.map((f) => f.radiusMm)).toEqual([2500, config.flashRadiusMm]);
  });
});
