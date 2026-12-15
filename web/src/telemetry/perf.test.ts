import { describe, expect, it } from "vitest";
import { createPerfSampler, gpuLabel, perfEvent } from "./perf";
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

describe("性能采样带上画面参数（2026-12-15：定位用户机器上的低帧率）", () => {
  const display = { dpr: 2, canvas_w: 2880, canvas_h: 1620, render_resolution: 1.5, gpu_renderer: "ANGLE (Intel, Iris)", frame_cap: 60 };

  it("给了画面参数就原样带上", () => {
    expect(perfEvent([16, 16], "world", true, null, 1, display)).toMatchObject(display);
  });

  it("采样器每次发事件时现取画面参数", () => {
    const events: UiEvent[] = [];
    let res = 1.5;
    const s = createPerfSampler({ intervalMs: 100, scene: "world", sampleRate: 1, foreground: () => true, memoryMb: () => null, emit: (e) => events.push(e), display: () => ({ ...display, render_resolution: res }) });
    s.frame(16, 0);
    s.frame(16, 100);
    res = 1;
    s.frame(16, 200);
    expect(events.map((e) => ("render_resolution" in e ? e.render_resolution : null))).toEqual([1.5, 1]);
  });

  it("GPU 型号只留前 64 个字符，取不到时为空", () => {
    expect(gpuLabel("x".repeat(100))).toHaveLength(64);
    expect(gpuLabel(null)).toBeNull();
  });
});
