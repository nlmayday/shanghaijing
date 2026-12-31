// 单位动作时间线（P1 v0.1）：纯函数。服务端事件（CastStarted、DamageDealt、死亡）→ 此刻该播哪个精灵动作、播到哪。
// 只是画面：时刻全来自服务端事件，客户端不判定出手与命中。P1-S07 合入后（CastStarted 带绝对提交时刻与
// 后摇结束时刻），只改 castTiming 一处。参数取 fx-config.json 的 actions。
import fxConfig from "../fx/fx-config.json";

const cfg = fxConfig.actions;

export type ActionName = "stance" | "run" | "swing" | "cast" | "hit" | "die";
export type CastStyle = "swing" | "cast";

/** CastStarted 里与动作有关的字段（现有协议）。 */
export interface CastEventTimes {
  readonly windupMs: number;
  readonly commitAtMs: number;
  readonly recoveryMs: number;
  readonly windupRemainingMs: number;
  /** P1-S07：服务端给的绝对提交时刻与后摇结束时刻（Unix 毫秒）；0 或缺省表示没有。 */
  readonly commitAtUnixMs?: number;
  readonly recoveryEndUnixMs?: number;
}

/** 一次出招在本地时钟上的时刻。 */
export interface CastTiming {
  readonly style: CastStyle;
  /** 起手（前摇开始）。 */
  readonly startMs: number;
  /** 提交（挥出）。 */
  readonly commitMs: number;
  /** 收招结束，之后回到站立或跑动。 */
  readonly endMs: number;
  /** 这招的专用动作名（fx-config skillActions），精灵有就播它。 */
  readonly variant?: string;
}

export interface ActorAnimState {
  readonly cast: CastTiming | null;
  readonly hitAtMs: number | null;
  readonly diedAtMs: number | null;
}

/** progress：按出招进度取帧（0 到 1）；clock：按动作自己的时长与循环方式，用 elapsedMs 取帧。 */
export interface ActionFrame {
  readonly action: ActionName;
  readonly mode: "progress" | "clock";
  readonly progress: number;
  readonly elapsedMs: number;
  /** 单位此刻的移速（毫米/秒）：跑动时按它和帧表步距换周期（不打滑）；不给按动作自己的时长。 */
  readonly speedMmPerS?: number;
  /** 临时覆盖帧表步距（米，验收页目测调步距用）；世界里不给。 */
  readonly strideM?: number;
  /** 跑动周期下限（毫秒）：世界里玩家给 render-config runCycleMinMs.player，怪物不给（照步距算）；验收页 &mincycle= 也走它。 */
  readonly minCycleMs?: number;
  /** 出招中的专用动作名（CastTiming.variant）；精灵有就播它，没有按 action 回退。 */
  readonly variant?: string;
}

const swingSkills: ReadonlySet<string> = new Set(cfg.swingSkills);

/** 普攻（配置里的挥砍技能）播挥砍，其余玩家技能播施法；怪物按配置。 */
export function castStyleOf(skillId: string, isPlayer: boolean): CastStyle {
  if (!isPlayer) return cfg.monsterStyle as CastStyle;
  return swingSkills.has(skillId) ? "swing" : "cast";
}

const skillActions: Readonly<Record<string, string>> = cfg.skillActions;

/** 这招的专用动作名：服务端 CastStarted.anim 有值就用它（后端 2026-12-31），否则取 fx-config 的登记；都没有为 undefined。 */
export function castVariantOf(skillId: string, anim?: string): string | undefined {
  if (anim !== undefined && anim !== "") return anim;
  return skillActions[skillId];
}

/**
 * 动作时间线的输入，字段对上 P1-S07：CastStarted.commit_at_unix_ms（挥出时刻）、recovery_end_unix_ms（收招结束），
 * 以及 windup_ms（起手 = 挥出 − 前摇）。时刻是服务端 Unix 毫秒，由调用方给的 toLocal 换成本地时钟。
 */
export interface AbsCastTimes {
  readonly windupMs: number;
  readonly commitAtUnixMs: number;
  readonly recoveryEndUnixMs: number;
}

/** S07 之前：用现有字段（相对时长、前摇剩余）与收到时刻算出同样的量（此时“Unix 毫秒”就是本地时钟）。 */
export function legacyCastTimes(ev: CastEventTimes, receivedAtMs: number): AbsCastTimes {
  const remaining = Math.max(0, Math.min(ev.windupRemainingMs, ev.windupMs));
  const startMs = receivedAtMs - (ev.windupMs - remaining);
  const commitAt = ev.commitAtMs > 0 ? ev.commitAtMs : ev.windupMs;
  const commitAtUnixMs = Math.max(receivedAtMs, startMs + commitAt);
  return { windupMs: ev.windupMs, commitAtUnixMs, recoveryEndUnixMs: commitAtUnixMs + ev.recoveryMs };
}

const identity = (ms: number): number => ms;

/** 绝对时刻 → 本地的起手、挥出、收招结束。没有后摇时收招停在最后一帧 minHoldMs，有后摇时至少播完挥出。 */
export function castTimingOf(t: AbsCastTimes, style: CastStyle, toLocal: (unixMs: number) => number = identity): CastTiming {
  const commitMs = toLocal(t.commitAtUnixMs);
  const recoveryEnd = toLocal(t.recoveryEndUnixMs);
  const endMs = recoveryEnd > commitMs ? Math.max(recoveryEnd, commitMs + cfg.strikeMs) : commitMs + cfg.strikeMs + cfg.minHoldMs;
  return { style, startMs: commitMs - t.windupMs, commitMs, endMs };
}

/**
 * CastStarted → 起手、挥出、收招结束的本地时刻。有服务端绝对时刻（P1-S07）且给了换算函数时直接用它们；
 * 否则按收到时刻 receivedAtMs 推算（旧算法）。
 */
export function castTiming(ev: CastEventTimes, receivedAtMs: number, style: CastStyle, toLocal?: (unixMs: number) => number): CastTiming {
  const commitAtUnixMs = ev.commitAtUnixMs ?? 0;
  if (toLocal !== undefined && commitAtUnixMs > 0) {
    const recoveryEndUnixMs = Math.max(commitAtUnixMs, ev.recoveryEndUnixMs ?? 0);
    return castTimingOf({ windupMs: ev.windupMs, commitAtUnixMs, recoveryEndUnixMs }, style, toLocal);
  }
  return castTimingOf(legacyCastTimes(ev, receivedAtMs), style);
}

function castProgress(c: CastTiming, nowMs: number): number {
  if (nowMs < c.commitMs) {
    const span = c.commitMs - c.startMs;
    const t = span <= 0 ? 1 : Math.max(0, nowMs - c.startMs) / span;
    return cfg.windupFrac * Math.min(1, t);
  }
  const t = Math.min(1, (nowMs - c.commitMs) / cfg.strikeMs);
  return cfg.windupFrac + (1 - cfg.windupFrac) * t;
}

const clock = (action: ActionName, elapsedMs: number): ActionFrame => ({ action, mode: "clock", progress: 0, elapsedMs });

/** 普攻规则：前摇内移动取消这次攻击，后摇内移动提前结束收招；挥出那一下不被移动打断。 */
function interruptedByMove(c: CastTiming, nowMs: number, moving: boolean): boolean {
  return moving && (nowMs < c.commitMs || nowMs >= c.commitMs + cfg.strikeMs);
}

/** 此刻的动作：死亡 > 出招（移动可打断）> 受击 > 跑动 > 站立。 */
export function actionAt(s: ActorAnimState, nowMs: number, moving: boolean): ActionFrame {
  if (s.diedAtMs !== null) return clock("die", Math.max(0, nowMs - s.diedAtMs));
  const c = s.cast;
  if (c !== null && nowMs >= c.startMs && nowMs < c.endMs && !interruptedByMove(c, nowMs, moving)) {
    const frame: ActionFrame = { action: c.style, mode: "progress", progress: castProgress(c, nowMs), elapsedMs: nowMs - c.startMs };
    return c.variant === undefined ? frame : { ...frame, variant: c.variant };
  }
  if (s.hitAtMs !== null && nowMs >= s.hitAtMs && nowMs - s.hitAtMs < cfg.hitMs) return clock("hit", nowMs - s.hitAtMs);
  return clock(moving ? "run" : "stance", nowMs);
}

/** 进度换帧号：0 是第一帧，1 是最后一帧。 */
export function frameOfProgress(progress: number, frames: number): number {
  if (frames <= 1) return 0;
  return Math.max(0, Math.min(frames - 1, Math.floor(progress * frames)));
}

/**
 * 帧表给了命中帧时按进度换帧号：前摇（进度 0 到 windupFrac）播第 0 到 hitFrame−1 帧，挥出那一刻正好是 hitFrame，
 * 之后播到最后一帧。只对齐画面，伤害与命中时刻仍以服务端事件为准。
 */
export function frameOfProgressHit(progress: number, frames: number, hitFrame: number): number {
  if (frames <= 1) return 0;
  const p = Math.max(0, Math.min(1, progress));
  if (p < cfg.windupFrac) return Math.max(0, Math.min(hitFrame - 1, Math.floor((p / cfg.windupFrac) * hitFrame)));
  const after = frames - hitFrame;
  return Math.min(frames - 1, hitFrame + Math.floor(((p - cfg.windupFrac) / (1 - cfg.windupFrac)) * after));
}

const fallbacks: Readonly<Record<ActionName, readonly string[]>> = cfg.fallbacks;

/** 精灵缺这个动作时按配置回退到相近的，最后回退站立。 */
export function pickAction(want: ActionName, has: (name: string) => boolean): string {
  for (const name of fallbacks[want]) if (has(name)) return name;
  return "stance";
}

/**
 * 这一帧该取精灵的哪个动作：出招专用动作（精灵有时）优先，否则按动作回退链。专用动作在图集里找不到时调 onMissing
 * （服务端只校验 anim 写在怪物技能上，不比对图集，总指挥 2026-12-31），调用方在开发构建里报警告。
 */
export function pickFrameAction(frame: ActionFrame, has: (name: string) => boolean, onMissing?: (variant: string) => void): string {
  if (frame.variant !== undefined) {
    if (has(frame.variant)) return frame.variant;
    onMissing?.(frame.variant);
  }
  return pickAction(frame.action, has);
}
