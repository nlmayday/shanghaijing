import { describe, expect, it, vi } from "vitest";
import { createDefaultFx } from "../../default-fx";
import { createFxRegistry } from "../../registry";
import { registeredFxKeys } from "../../skill-fx";
import type { FxSpecLog } from "../../testing/stage-log";
import { recordingStage } from "../../testing/stage-log";
import type { FxCue } from "../../types";
import { qingmingLoaders } from "./index";

const cue = (key: string, over: Partial<FxCue> = {}): FxCue => ({
  kind: "impact",
  key,
  sourceId: 1n,
  targetIds: [9n],
  serverTick: 1n,
  origin: { xMm: 0, yMm: 0 },
  ...over,
});

describe("qingming presentation module", () => {
  it("registers every sword key that is not a core default and loads each to a module", async () => {
    const keys = registeredFxKeys().filter((k) => k.startsWith("fx_qmj_"));
    expect(keys.length).toBeGreaterThanOrEqual(7);
    const registry = createFxRegistry(qingmingLoaders, createDefaultFx());
    const fallback = createDefaultFx();
    for (const key of keys) {
      expect(Object.keys(qingmingLoaders), key).toContain(key);
      const m = await registry.resolve(key);
      expect(typeof m.play, key).toBe("function");
      expect(m, key).not.toBe(fallback);
    }
  });

  it("falls back to the default presentation for an unregistered key", async () => {
    const report = vi.fn();
    const registry = createFxRegistry(qingmingLoaders, createDefaultFx(), report);
    const log: FxSpecLog = { telegraph: [], flash: [], projectile: [] };
    (await registry.resolve("fx_qmj_not_there")).play(cue("fx_qmj_not_there"), recordingStage(log));
    expect(log.flash).toHaveLength(1);
    expect(report).not.toHaveBeenCalled();
  });

  it("draws the field zone as a circle at the warning origin for the zone duration", async () => {
    const registry = createFxRegistry(qingmingLoaders, createDefaultFx());
    const log: FxSpecLog = { telegraph: [], flash: [], projectile: [] };
    const zone = cue("fx_qmj_q2_zone", { kind: "zone", origin: { xMm: 4000, yMm: 2000 }, area: { radiusMm: 2500 }, durationMs: 3000 });
    (await registry.resolve("fx_qmj_q2_zone")).play(zone, recordingStage(log));
    expect(log.telegraph).toHaveLength(1);
    expect(log.telegraph[0]).toMatchObject({ shape: "circle", origin: { xMm: 4000, yMm: 2000 }, area: { radiusMm: 2500 }, durationMs: 3000 });
  });

  it("draws a heavy hit larger than a light hit", async () => {
    const registry = createFxRegistry(qingmingLoaders, createDefaultFx());
    const sizes: number[] = [];
    for (const key of ["fx_qmj_hit_light", "fx_qmj_hit_heavy"]) {
      const log: FxSpecLog = { telegraph: [], flash: [], projectile: [] };
      (await registry.resolve(key)).play(cue(key), recordingStage(log));
      expect(log.flash.length, key).toBeGreaterThan(0);
      sizes.push(log.flash[0]?.radiusMm ?? 0);
    }
    expect(sizes[1]).toBeGreaterThan(sizes[0] ?? 0);
  });

  it("draws the dash cast as a streak from the caster to the target", async () => {
    const registry = createFxRegistry(qingmingLoaders, createDefaultFx());
    const log: FxSpecLog = { telegraph: [], flash: [], projectile: [], effect: [] };
    const c = cue("fx_qmj_cast_dash", { kind: "cast", origin: { xMm: 0, yMm: 0 }, targetPoint: { xMm: 6000, yMm: 0 } });
    (await registry.resolve("fx_qmj_cast_dash")).play(c, recordingStage(log));
    expect(log.effect).toHaveLength(1);
    expect(log.effect?.[0]).toMatchObject({ kind: "trail", from: { xMm: 0, yMm: 0 }, to: { xMm: 6000, yMm: 0 } });
  });
});
