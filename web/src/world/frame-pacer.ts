// 帧率上限按屏幕刷新对齐（跑动卡顿修复，总指挥 2026-12-02）。
// PixiJS 自带的 maxFPS 把帧间隔截成整毫秒再与 1000/上限 比较：60 Hz 屏幕上 16 < 16.67，周期性丢帧，
// 其他刷新率下帧间隔也忽长忽短。这里改为：量出屏幕刷新间隔（最近若干次的中位数），每 N 次刷新跑一次世界，
// N = round(上限对应的间隔 / 刷新间隔)，至少 1。宁可略超上限（144 Hz 上限 60 跑 72 帧），也保证间隔均匀。
export interface FramePacer {
  /** 每次 requestAnimationFrame 调用一次；返回这一帧是否跑世界（更新与渲染）。 */
  shouldRun(nowMs: number): boolean;
  /** 帧率上限；0 或负数表示不限。 */
  setCap(fps: number): void;
}

/** 量刷新间隔用的样本数。 */
const WINDOW = 31;
/** 超过这个间隔的样本不计入（切后台、调试断点、加载卡顿）。 */
const MAX_SAMPLE_MS = 100;
const MS_PER_S = 1000;

export function createFramePacer(): FramePacer {
  const samples: number[] = [];
  let last: number | null = null;
  let cap = 0;
  let sinceRun = 0;

  const refreshMs = (): number | null => {
    if (samples.length === 0) return null;
    const sorted = [...samples].sort((a, b) => a - b);
    return sorted[Math.floor(sorted.length / 2)] ?? null;
  };

  const stride = (): number => {
    const refresh = refreshMs();
    if (cap <= 0 || refresh === null || refresh <= 0) return 1;
    return Math.max(1, Math.round(MS_PER_S / cap / refresh));
  };

  return {
    shouldRun(nowMs) {
      if (last !== null) {
        const dt = nowMs - last;
        if (dt > 0 && dt <= MAX_SAMPLE_MS) {
          samples.push(dt);
          if (samples.length > WINDOW) samples.shift();
        }
      }
      last = nowMs;
      sinceRun += 1;
      if (sinceRun < stride()) return false;
      sinceRun = 0;
      return true;
    },
    setCap(fps) {
      cap = Number.isFinite(fps) ? fps : 0;
    },
  };
}
