import { describe, expect, it, vi } from "vitest";
import { createFxRegistry } from "./registry";
import type { FxCue, FxModule } from "./types";

interface TestStage {
  readonly played: string[];
}

function module(name: string): FxModule<TestStage> {
  return { play: (cue: FxCue, stage: TestStage) => void stage.played.push(`${name}:${cue.key}`) };
}

describe("createFxRegistry", () => {
  const fallback = module("default");

  it("resolves a registered key to its module", async () => {
    const sword = module("sword");
    const reg = createFxRegistry<TestStage>({ "fx.qm.duanyue": () => Promise.resolve(sword) }, fallback);
    expect(await reg.resolve("fx.qm.duanyue")).toBe(sword);
  });

  it("falls back to the default presentation for unknown keys", async () => {
    const reg = createFxRegistry<TestStage>({}, fallback);
    expect(await reg.resolve("fx.unknown")).toBe(fallback);
  });

  it("falls back and reports when a module fails to load", async () => {
    const report = vi.fn();
    const failure = new Error("chunk failed");
    const reg = createFxRegistry<TestStage>({ "fx.broken": () => Promise.reject(failure) }, fallback, report);
    expect(await reg.resolve("fx.broken")).toBe(fallback);
    expect(report).toHaveBeenCalledWith("fx.broken", failure);
  });

  it("loads each key once", async () => {
    const loader = vi.fn(() => Promise.resolve(module("zone")));
    const reg = createFxRegistry<TestStage>({ "fx.qm.zone": loader }, fallback);
    const [a, b] = await Promise.all([reg.resolve("fx.qm.zone"), reg.resolve("fx.qm.zone")]);
    expect(a).toBe(b);
    expect(loader).toHaveBeenCalledTimes(1);
  });

  it("does not resolve inherited object keys", async () => {
    const reg = createFxRegistry<TestStage>({}, fallback);
    expect(await reg.resolve("toString")).toBe(fallback);
  });
});
