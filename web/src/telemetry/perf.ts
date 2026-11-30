// 性能采样（06_data/03 §9 client.performance.sampled）：帧率分位、内存、场景。
import type { UiEvent } from "./ui-events";

const round1 = (n: number): number => Math.round(n * 10) / 10;

function median(sortedAsc: readonly number[]): number {
  const mid = sortedAsc.length >> 1;
  const hi = sortedAsc[mid] ?? 0;
  return sortedAsc.length % 2 === 1 ? hi : ((sortedAsc[mid - 1] ?? hi) + hi) / 2;
}

/** 由一段时间内的帧间隔（毫秒）算出事件：fps_p50 取帧间隔中位数，fps_low1 取最慢 1% 帧的平均帧率。 */
export function perfEvent(
  frameMs: readonly number[],
  scene: string,
  foreground: boolean,
  memoryMb: number | null,
  sampleRate: number,
): UiEvent {
  const sorted = frameMs.filter((v) => v > 0).sort((a, b) => a - b);
  let p50 = 0;
  let low1 = 0;
  if (sorted.length > 0) {
    p50 = 1000 / median(sorted);
    const worst = sorted.slice(sorted.length - Math.max(1, Math.ceil(sorted.length * 0.01)));
    low1 = 1000 / (worst.reduce((a, b) => a + b, 0) / worst.length);
  }
  return {
    name: "client.performance.sampled",
    sample_rate: sampleRate,
    foreground,
    scene,
    fps_p50: round1(p50),
    fps_low1: round1(low1),
    memory_mb: memoryMb,
  };
}

export interface PerfSamplerOptions {
  readonly intervalMs: number;
  readonly scene: string;
  readonly sampleRate: number;
  readonly foreground: () => boolean;
  readonly memoryMb: () => number | null;
  readonly emit: (event: UiEvent) => void;
}

/** 每帧喂入帧间隔，满一个间隔就汇总成一条事件发出，然后重新开始。采样率的取舍由发送器按事件名做。 */
export function createPerfSampler(opts: PerfSamplerOptions): { readonly frame: (dtMs: number, nowMs: number) => void } {
  let frames: number[] = [];
  let windowStart: number | null = null;
  return {
    frame(dtMs, nowMs) {
      windowStart ??= nowMs;
      frames.push(dtMs);
      if (nowMs - windowStart < opts.intervalMs) return;
      opts.emit(perfEvent(frames, opts.scene, opts.foreground(), opts.memoryMb(), opts.sampleRate));
      frames = [];
      windowStart = nowMs;
    },
  };
}
