// diag-drift 的偏差分类（总指挥 2026-12-18）：纯函数，实跑与回放存档用同一份。

/** 一个“乙所见 − 甲预测”采样；staleMs、allowM 只在乙手里的 tick 已陈旧时有。 */
export interface Residual {
  readonly t: number;
  readonly errM: number;
  readonly staleMs?: number;
  readonly allowM?: number;
  /** 以它为中心的局部窗口里陈旧采样占比超过上限：抖动采样，只报告不断言。 */
  readonly jitter?: boolean;
}

export interface JitterRule {
  /** 局部窗口总宽（毫秒），以采样为中心。 */
  readonly windowMs: number;
  /** 窗口里陈旧采样占比超过它，中心采样记为抖动采样。 */
  readonly maxShare: number;
}

/** 给每个采样标局部抖动：以它为中心取 windowMs 宽的窗口，窗口里陈旧占比超过 maxShare 即抖动采样。 */
export function markJitter(residual: readonly Residual[], rule: JitterRule): Residual[] {
  const half = rule.windowMs / 2;
  let lo = 0;
  let hi = 0;
  let stale = 0;
  return residual.map((r) => {
    while (hi < residual.length && (residual[hi] as Residual).t <= r.t + half) {
      if ((residual[hi] as Residual).staleMs !== undefined) stale += 1;
      hi += 1;
    }
    while ((residual[lo] as Residual).t < r.t - half) {
      if ((residual[lo] as Residual).staleMs !== undefined) stale -= 1;
      lo += 1;
    }
    const jitter = stale / (hi - lo) > rule.maxShare;
    const rest: Residual = { t: r.t, errM: r.errM, ...(r.staleMs === undefined ? {} : { staleMs: r.staleMs }), ...(r.allowM === undefined ? {} : { allowM: r.allowM }) };
    return jitter ? { ...rest, jitter: true } : rest;
  });
}

export interface Classified {
  /** 计入偏差上限的采样：不陈旧、也不是抖动采样。 */
  readonly maxResidualM: number;
  readonly staleShare: number;
  /** 陈旧且超出“底数 + 移速 × 超出一个 tick 的陈旧时间”、又不是抖动采样的：要断言的。 */
  readonly staleOver: readonly Residual[];
  readonly jitterCount: number;
  readonly jitterShare: number;
  /** 抖动采样里超出可解释范围的（只报告）。 */
  readonly jitterOver: readonly Residual[];
}

export function classify(residual: readonly Residual[], baseM: number): Classified {
  const n = residual.length;
  const over = (r: Residual): boolean => r.staleMs !== undefined && r.errM > (r.allowM ?? baseM);
  const counted = residual.filter((r) => r.staleMs === undefined && r.jitter !== true);
  const jitter = residual.filter((r) => r.jitter === true);
  return {
    maxResidualM: counted.length === 0 ? Number.NaN : Math.max(...counted.map((r) => r.errM)),
    staleShare: n === 0 ? 0 : residual.filter((r) => r.staleMs !== undefined).length / n,
    staleOver: residual.filter((r) => r.jitter !== true && over(r)),
    jitterCount: jitter.length,
    jitterShare: n === 0 ? 0 : jitter.length / n,
    jitterOver: jitter.filter(over),
  };
}

export interface Point {
  readonly t: number;
  readonly x: number;
  readonly y: number;
}

/**
 * 甲离乙最远多少米，只算“滑出场景”之前的采样（inScene 第一次为假之前），滑出之后的另算、只记一笔。
 * 推墙段贴墙滑出崖的南北端是合法结束，之后甲会离开乙的看守范围。
 */
export function farthestBefore(samples: readonly Point[], watcher: { readonly x: number; readonly y: number }, inScene: (p: Point) => boolean): { readonly inM: number; readonly afterM: number | null; readonly leftAt: number | null } {
  const cut = samples.findIndex((p) => !inScene(p));
  const before = cut < 0 ? samples : samples.slice(0, cut);
  const after = cut < 0 ? [] : samples.slice(cut);
  const dist = (p: Point): number => Math.hypot(p.x - watcher.x, p.y - watcher.y);
  return {
    inM: Math.max(0, ...before.map(dist)),
    afterM: after.length === 0 ? null : Math.max(...after.map(dist)),
    leftAt: cut < 0 ? null : (samples[cut] as Point).t,
  };
}
