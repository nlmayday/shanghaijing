// 服务端时间估计：把本地时钟换算成服务端 tick 与 Unix 毫秒。
//
// 每收到一帧，用“本地到达时刻 - 该 tick 在服务端时间轴上的位置”得到一个偏移样本。
// 偏移越小说明这一帧延迟越低：样本更小时立即采纳（追上最快的路径），
// 更大时只按小比例跟随（一次抖动不会把渲染时间带跑）。
// tick 频率来自 WorldSnapshot，不在这里写死。
export interface ServerClock {
  reset(anchor: { tick: number; unixMs: number; localMs: number; tickHz: number }): void;
  observe(tick: number, localMs: number): void;
  /** 每帧带的服务端 Unix 毫秒（P1-S07）：Unix 时间单独校正，不受实际 tick 快慢偏离名义频率影响。 */
  observeUnix(unixMs: number, localMs: number): void;
  /** 此刻服务端大致走到第几个 tick（可为小数）。还没有锚点时为 0。 */
  tickAt(localMs: number): number;
  /** 此刻的服务端 Unix 毫秒估计。还没有锚点时为 0。 */
  unixAt(localMs: number): number;
}

export function createServerClock(riseSmoothingPermille: number): ServerClock {
  let anchorTick = 0;
  let anchorUnixMs = 0;
  let tickHz = 0;
  let offsetMs = 0;
  /** 本地时刻减服务端 Unix 时刻；收到过 Unix 样本后 unixAt 用它。 */
  let unixOffsetMs = 0;
  let haveUnix = false;
  const follow = (current: number, sample: number): number =>
    sample < current ? sample : current + ((sample - current) * riseSmoothingPermille) / 1000;

  const tickTimeMs = (tick: number): number => ((tick - anchorTick) * 1000) / tickHz;

  return {
    reset(anchor) {
      anchorTick = anchor.tick;
      anchorUnixMs = anchor.unixMs;
      tickHz = anchor.tickHz;
      offsetMs = anchor.localMs;
      unixOffsetMs = anchor.localMs - anchor.unixMs;
      haveUnix = false;
    },
    observe(tick, localMs) {
      if (tickHz <= 0) return;
      const sample = localMs - tickTimeMs(tick);
      offsetMs = follow(offsetMs, sample);
    },
    observeUnix(unixMs, localMs) {
      if (tickHz <= 0 || unixMs <= 0) return;
      unixOffsetMs = follow(unixOffsetMs, localMs - unixMs);
      haveUnix = true;
    },
    tickAt: (localMs) => (tickHz <= 0 ? 0 : anchorTick + ((localMs - offsetMs) * tickHz) / 1000),
    unixAt: (localMs) => (tickHz <= 0 ? 0 : haveUnix ? localMs - unixOffsetMs : anchorUnixMs + (localMs - offsetMs)),
  };
}
