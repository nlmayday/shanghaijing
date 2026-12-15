// 世界画面的渲染分辨率（总指挥 2026-12-15：用户机器上帧率 p50 只有 30，瓶颈判断在 GPU 填充率）。
// 设置“画面清晰度”：自动、高取设备像素比但不超过 highMax；标准固定 standard（1 倍）。
// 自动档按每次 requestAnimationFrame 的间隔量帧率（与帧率上限设置无关），逐秒统计，
// 连续 downgradeAfterMs 都低于 downgradeBelowFps 就降到标准档，只降一次、不升回，免得来回抖。
// 只影响画面，不涉及玩法。

export type RenderClarity = "auto" | "high" | "standard";

export interface ResolutionConfig {
  readonly highMax: number;
  readonly standard: number;
  readonly downgradeBelowFps: number;
  readonly downgradeAfterMs: number;
  /** 超过这个间隔的帧不计入（切后台、加载卡顿、调试断点）。 */
  readonly ignoreGapMs: number;
}

const BUCKET_MS = 1000;
const MS_PER_S = 1000;

export function initialResolution(clarity: RenderClarity, devicePixelRatio: number, cfg: ResolutionConfig): number {
  if (clarity === "standard") return cfg.standard;
  return Math.max(cfg.standard, Math.min(devicePixelRatio || cfg.standard, cfg.highMax));
}

export interface ResolutionGovernor {
  readonly current: () => number;
  /** 每次 requestAnimationFrame 调用一次；需要换分辨率时返回新值，否则返回 null。 */
  readonly sample: (nowMs: number) => number | null;
}

export function createResolutionGovernor(clarity: RenderClarity, devicePixelRatio: number, cfg: ResolutionConfig): ResolutionGovernor {
  let resolution = initialResolution(clarity, devicePixelRatio, cfg);
  let settled = clarity !== "auto" || resolution <= cfg.standard;
  let last: number | null = null;
  let bucketMs = 0;
  let bucketFrames = 0;
  let lowMs = 0;

  const closeBucket = (): boolean => {
    const fps = (bucketFrames * MS_PER_S) / bucketMs;
    lowMs = fps < cfg.downgradeBelowFps ? lowMs + bucketMs : 0;
    bucketMs = 0;
    bucketFrames = 0;
    return lowMs >= cfg.downgradeAfterMs;
  };

  return {
    current: () => resolution,
    sample(nowMs) {
      const prev = last;
      last = nowMs;
      if (settled || prev === null) return null;
      const dt = nowMs - prev;
      if (dt <= 0 || dt > cfg.ignoreGapMs) return null;
      bucketMs += dt;
      bucketFrames += 1;
      if (bucketMs < BUCKET_MS || !closeBucket()) return null;
      settled = true;
      resolution = cfg.standard;
      return resolution;
    },
  };
}
