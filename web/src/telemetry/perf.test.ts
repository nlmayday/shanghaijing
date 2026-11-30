import { describe, expect, it } from "vitest";
import { createPerfSampler, perfEvent } from "./perf";
import type { UiEvent } from "./ui-events";

describe("createPerfSampler", () => {
  const mk = (): { emitted: UiEvent[]; frame: (dt: number, t: number) => void } => {
    const emitted: UiEvent[] = [];
    const s = createPerfSampler({
      intervalMs: 1000,
      scene: "world",
      sampleRate: 0.1,
      foreground: () => true,
      memoryMb: () => 64,
      emit: (e) => emitted.push(e),
    });
    return { emitted, frame: s.frame };
  };

  it("emits one event per interval with the frames of that interval, then starts over", () => {
    const { emitted, frame } = mk();
    for (let t = 0; t <= 1000; t += 20) frame(20, t);
    expect(emitted).toHaveLength(1);
    expect(emitted[0]).toMatchObject({ name: "client.performance.sampled", scene: "world", fps_p50: 50, memory_mb: 64, foreground: true, sample_rate: 0.1 });
    for (let t = 1020; t <= 2020; t += 10) frame(10, t);
    expect(emitted).toHaveLength(2);
    expect(emitted[1]).toMatchObject({ fps_p50: 100 });
  });

  it("emits nothing before the interval has passed", () => {
    const { emitted, frame } = mk();
    frame(16, 0);
    frame(16, 500);
    expect(emitted).toHaveLength(0);
  });
});

describe("perfEvent", () => {
  it("reports p50 fps and the 1% low from frame times", () => {
    const frames = [...Array.from({ length: 99 }, () => 16), 50];
    const ev = perfEvent(frames, "world", true, 120, 0.1);
    expect(ev).toEqual({
      name: "client.performance.sampled",
      sample_rate: 0.1,
      foreground: true,
      scene: "world",
      fps_p50: 62.5,
      fps_low1: 20,
      memory_mb: 120,
    });
  });

  it("reports null memory when the browser cannot measure it", () => {
    const ev = perfEvent([16, 16], "world", false, null, 1);
    expect(ev).toMatchObject({ memory_mb: null, foreground: false });
  });

  it("returns zero fps for an empty sample", () => {
    expect(perfEvent([], "world", true, null, 1)).toMatchObject({ fps_p50: 0, fps_low1: 0 });
  });
});
