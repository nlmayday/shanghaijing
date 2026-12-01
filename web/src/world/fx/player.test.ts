import { describe, expect, it, vi } from "vitest";
import { createFxRegistry } from "./registry";
import { createFxPlayer } from "./player";
import type { FxStage } from "./stage";
import type { FxCue, FxModule } from "./types";

const stage = (log: string[]): FxStage => ({
  telegraph: () => void log.push("telegraph"),
  flash: () => void log.push("flash"),
  effect: () => void log.push("effect"),
  projectile: () => void log.push("projectile"),
});

const cue: FxCue = { kind: "impact", key: "fx.qm.duanyue", sourceId: 1n, targetIds: [2n], serverTick: 5n, origin: { xMm: 0, yMm: 0 } };

function setup(loaders: Parameters<typeof createFxRegistry<FxStage>>[0]): { log: string[]; report: ReturnType<typeof vi.fn>; play: () => Promise<void> } {
  const log: string[] = [];
  const report = vi.fn();
  const fallback: FxModule<FxStage> = { play: (_c, s) => s.flash({ origin: { xMm: 0, yMm: 0 }, radiusMm: 1, hostile: false, colorToken: null }) };
  const registry = createFxRegistry<FxStage>(loaders, fallback, report);
  const player = createFxPlayer(registry, fallback, report);
  return { log, report, play: () => player.play(cue, stage(log)) };
}

describe("createFxPlayer", () => {
  it("loads the module for the cue key lazily and plays it", async () => {
    const loader = vi.fn(() => Promise.resolve<FxModule<FxStage>>({ play: (_c, s) => s.projectile({ from: { xMm: 0, yMm: 0 }, to: { xMm: 1, yMm: 1 }, durationMs: 1, hostile: false, colorToken: null }) }));
    const t = setup({ "fx.qm.duanyue": loader });
    expect(loader).not.toHaveBeenCalled();
    await t.play();
    expect(loader).toHaveBeenCalledTimes(1);
    expect(t.log).toEqual(["projectile"]);
  });

  it("uses the default presentation for an unregistered key", async () => {
    const t = setup({});
    await t.play();
    expect(t.log).toEqual(["flash"]);
    expect(t.report).not.toHaveBeenCalled();
  });

  it("falls back and reports when the module fails to load, without rejecting", async () => {
    const t = setup({ "fx.qm.duanyue": () => Promise.reject(new Error("chunk")) });
    await expect(t.play()).resolves.toBeUndefined();
    expect(t.log).toEqual(["flash"]);
    expect(t.report).toHaveBeenCalledWith("fx.qm.duanyue", expect.any(Error));
  });

  it("falls back and reports when a module throws while playing", async () => {
    const t = setup({ "fx.qm.duanyue": () => Promise.resolve<FxModule<FxStage>>({ play: () => { throw new Error("boom"); } }) });
    await expect(t.play()).resolves.toBeUndefined();
    expect(t.log).toEqual(["flash"]);
    expect(t.report).toHaveBeenCalledWith("fx.qm.duanyue", expect.any(Error));
  });

  it("hands modules a read-only cue: mutation fails and the caller's cue is unchanged", async () => {
    let mutated = false;
    let called = false;
    const t = setup({
      "fx.qm.duanyue": () =>
        Promise.resolve<FxModule<FxStage>>({
          play: (c) => {
            called = true;
            (c as { key: string }).key = "hacked";
            (c.targetIds as bigint[]).push(9n);
            mutated = true;
          },
        }),
    });
    await t.play();
    expect(called).toBe(true);
    expect(mutated).toBe(false);
    expect(cue.key).toBe("fx.qm.duanyue");
    expect(cue.targetIds).toEqual([2n]);
  });
});
