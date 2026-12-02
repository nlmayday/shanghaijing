// 登录、选角、建角动态氛围的纯逻辑：动效开关、随机间隔、粒子布局。不碰 DOM，便于测试。
// 为什么不直接引用设置模块：它会把镜头、拾取等一串模块带进首屏脚本，所以这里只读同一个本地存储键（测试保证键一致）。
import config from "./ambience-config.json";

export interface MotionInputs {
  readonly reducedMotion: boolean;
  /** 设置里“界面动效”的值。 */
  readonly setting: boolean;
}

/** 系统要求减弱动效，或设置里关了：全部关掉，只留静态画面。 */
export function motionAllowed(i: MotionInputs): boolean {
  return !i.reducedMotion && i.setting;
}

/** 读设置里的“界面动效”；没存过、存储不可用或内容损坏都按默认（开）。 */
export function readMotionSetting(storage: Pick<Storage, "getItem"> | null): boolean {
  try {
    const raw = storage?.getItem(config.storageKey) ?? null;
    if (raw === null) return true;
    const parsed: unknown = JSON.parse(raw);
    if (typeof parsed !== "object" || parsed === null) return true;
    return (parsed as Record<string, unknown>)[config.settingId] !== false;
  } catch {
    return true;
  }
}

export interface IntervalRange {
  readonly minIntervalS: number;
  readonly maxIntervalS: number;
}

/** 下一次出现前的等待毫秒数：在 [min, max] 秒内均匀取值。随机源由调用方给。 */
export function nextDelayMs(range: IntervalRange, rand: () => number): number {
  const span = range.maxIntervalS - range.minIntervalS;
  return Math.round((range.minIntervalS + span * rand()) * 1000);
}

/** 开发构建里用 URL 参数 amb_meteor=<秒> 把流星与扫光间隔临时调短（截图用）；正式构建一律忽略。 */
export function debugIntervalS(hash: string, devBuild: boolean): number | null {
  if (!devBuild) return null;
  const m = /[?&]amb_meteor=([^&]*)/u.exec(hash);
  const n = m === null ? Number.NaN : Number(m[1]);
  return Number.isFinite(n) && n > 0 ? n : null;
}

/** 可复现的伪随机（mulberry32）：同一种子每次布局一样，渲染之间不跳。 */
export function seeded(seed: number): () => number {
  let a = seed >>> 0;
  return () => {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

type Pair = readonly number[];
const between = (r: () => number, p: Pair): number => (p[0] ?? 0) + ((p[1] ?? 0) - (p[0] ?? 0)) * r();

export interface Particle {
  readonly leftPct: number;
  readonly topPct: number;
  readonly riseVh: number;
  readonly driftVw: number;
  readonly durationS: number;
  /** 负数：一开始就已经飘在半路，不是同时从底下出发。 */
  readonly delayS: number;
  readonly sizeU: number;
  readonly gold: boolean;
}

interface ParticleConfig {
  readonly count: number;
  readonly seed: number;
  readonly zone: { readonly leftPct: number; readonly rightPct: number; readonly topPct: number; readonly bottomPct: number };
  readonly riseVh: Pair;
  readonly driftVw: Pair;
  readonly durationS: Pair;
  readonly sizeU: Pair;
  readonly goldShare: number;
}

export function makeParticles(c: ParticleConfig): readonly Particle[] {
  const r = seeded(c.seed);
  return Array.from({ length: c.count }, () => {
    const durationS = between(r, c.durationS);
    return {
      leftPct: between(r, [c.zone.leftPct, c.zone.rightPct]),
      topPct: between(r, [c.zone.topPct, c.zone.bottomPct]),
      riseVh: between(r, c.riseVh),
      driftVw: between(r, c.driftVw),
      durationS,
      delayS: -durationS * r(),
      sizeU: between(r, c.sizeU),
      gold: r() < c.goldShare,
    };
  });
}

export interface Petal {
  readonly leftPct: number;
  readonly fallVh: number;
  readonly driftVw: number;
  readonly durationS: number;
  readonly delayS: number;
  readonly sizeU: number;
  readonly spinDeg: number;
}

interface PetalConfig {
  readonly count: number;
  readonly seed: number;
  readonly zone: { readonly leftPct: number; readonly rightPct: number };
  readonly fallVh: Pair;
  readonly driftVw: Pair;
  readonly durationS: Pair;
  readonly sizeU: Pair;
  readonly spinDeg: Pair;
}

export function makePetals(c: PetalConfig): readonly Petal[] {
  const r = seeded(c.seed);
  return Array.from({ length: c.count }, () => {
    const durationS = between(r, c.durationS);
    return {
      leftPct: between(r, [c.zone.leftPct, c.zone.rightPct]),
      fallVh: between(r, c.fallVh),
      driftVw: between(r, c.driftVw),
      durationS,
      delayS: -durationS * r(),
      sizeU: between(r, c.sizeU),
      spinDeg: between(r, c.spinDeg),
    };
  });
}
