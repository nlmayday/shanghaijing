// 世界事件 → 表现提示（P1-F03）：施法开始出施放提示，提交时持续区域出区域提示，伤害出命中提示与受击反馈。
// P1 v0.1 另给出单位动作事实（施放者起手与收招）与命中的来源、暴击（打击感据此选参数）。
// 只读事件，不改状态层、不算伤害；技能没有表现键时命中走默认键，施放与区域不出。
import type { WorldEvent } from "../../gen/shj/v1/world_pb";
import { CastOutcome, HitWeight, type WarningShape } from "../../gen/shj/v1/world_combat_pb";
import type { HitStrength } from "./anim";
import config from "./fx-config.json";
import { fxKeysOf } from "./skill-fx";
import type { FxArea, FxCue, FxPointMm } from "./types";

export interface HitFact {
  readonly targetId: bigint;
  readonly sourceId: bigint;
  readonly strength: HitStrength;
  readonly critical: boolean;
}

/** 单位动作事实：起手（CastStarted 的时刻字段原样转交）或中止收招。 */
export type CastFact =
  | {
      readonly kind: "start";
      readonly casterId: bigint;
      readonly targetId: bigint;
      readonly skillId: string;
      readonly windupMs: number;
      readonly commitAtMs: number;
      readonly recoveryMs: number;
      readonly windupRemainingMs: number;
      /** P1-S07 绝对时刻（Unix 毫秒），0 表示没有。 */
      readonly commitAtUnixMs: number;
      readonly recoveryEndUnixMs: number;
      /** 重型技能（CastStarted.heavy）；地面预警画不画按它（手感裁定⑧）。 */
      readonly heavy?: boolean;
      /** 出招专用动作名（CastStarted.anim，后端 2026-12-31）；空串或没有播默认 attack。 */
      readonly anim?: string;
    }
  | { readonly kind: "cancel"; readonly casterId: bigint };

export interface CueOutput {
  readonly cues: readonly FxCue[];
  readonly hits: readonly HitFact[];
  readonly casts: readonly CastFact[];
}

export interface CueContext {
  readonly selfId: () => bigint | null;
  /** 实体此刻的位置（毫米）；未知返回 null。 */
  readonly positionOf: (id: bigint) => FxPointMm | null;
}

export interface CueBuilder {
  /** 处理一条下行事件；serverTick 取所在信封的 server_tick。 */
  onEvent(event: WorldEvent, serverTick: bigint): CueOutput;
}

type CastStarted = Extract<WorldEvent["event"], { case: "castStarted" }>["value"];
type SkillResolved = Extract<WorldEvent["event"], { case: "skillResolved" }>["value"];
type DamageDealt = Extract<WorldEvent["event"], { case: "damageDealt" }>["value"];

const NONE: CueOutput = { cues: [], hits: [], casts: [] };
const heavyKeys: ReadonlySet<string> = new Set(config.heavyKeys);
const ABORTED: ReadonlySet<CastOutcome> = new Set([CastOutcome.CANCELLED, CastOutcome.INTERRUPTED, CastOutcome.ABORTED]);

/**
 * 受击档位（顿帧、震屏、后仰据此选参数）：按服务端 DamageDealt.hit_weight（P1-S07，LIGHT/HEAVY），客户端不自己判断；
 * 服务端没给（UNSPECIFIED，旧服务端或模拟源）时退回“暴击或重击表现键为重”。
 */
export function hitStrengthOf(weight: HitWeight, critical: boolean, impactKey: string): HitStrength {
  if (weight === HitWeight.HEAVY) return "heavy";
  if (weight === HitWeight.LIGHT) return "light";
  return critical || heavyKeys.has(impactKey) ? "heavy" : "light";
}

function areaOf(w: WarningShape): FxArea {
  return { radiusMm: w.radiusMm, angleMdeg: w.angleMdeg, lengthMm: w.lengthMm, widthMm: w.widthMm };
}

function castFactOf(v: CastStarted): CastFact {
  return {
    kind: "start",
    casterId: v.casterEntityId,
    targetId: v.targetEntityId,
    skillId: v.skillId,
    windupMs: v.windupMs,
    commitAtMs: v.commitAtMs,
    recoveryMs: v.recoveryMs,
    windupRemainingMs: v.windupRemainingMs,
    commitAtUnixMs: Number(v.commitAtUnixMs),
    recoveryEndUnixMs: Number(v.recoveryEndUnixMs),
    ...(v.heavy ? { heavy: true } : {}),
    ...(v.anim !== "" ? { anim: v.anim } : {}),
  };
}

export function createCueBuilder(ctx: CueContext): CueBuilder {
  // 前摇中的预警形状，提交时给持续区域用；按根事件 ID 记。
  const warnings = new Map<bigint, WarningShape>();
  const hostile = (casterId: bigint): boolean => casterId !== ctx.selfId();
  const pointOf = (id: bigint): FxPointMm | undefined => (id === 0n ? undefined : (ctx.positionOf(id) ?? undefined));

  const onCast = (v: CastStarted, tick: bigint): CueOutput => {
    if (v.warning !== undefined) warnings.set(v.rootEventId, v.warning);
    const casts = [castFactOf(v)];
    const keys = fxKeysOf(v.skillId);
    if (keys === undefined) return { cues: [], hits: [], casts };
    const origin = ctx.positionOf(v.casterEntityId) ?? v.warning?.origin;
    const targetPoint = pointOf(v.targetEntityId);
    const cue: FxCue = {
      kind: "cast",
      key: keys.cast,
      sourceId: v.casterEntityId,
      targetIds: v.targetEntityId === 0n ? [] : [v.targetEntityId],
      serverTick: tick,
      hostile: hostile(v.casterEntityId),
      commitInMs: v.windupRemainingMs,
      ...(origin === undefined ? {} : { origin: { xMm: origin.xMm, yMm: origin.yMm } }),
      ...(targetPoint === undefined ? {} : { targetPoint }),
      ...(v.warning === undefined ? {} : { facingMdeg: v.warning.facing?.angleMdeg ?? 0, area: areaOf(v.warning) }),
    };
    return { cues: [cue], hits: [], casts };
  };

  const onResolved = (v: SkillResolved, tick: bigint): CueOutput => {
    const warning = warnings.get(v.rootEventId);
    warnings.delete(v.rootEventId);
    if (ABORTED.has(v.outcome)) return { cues: [], hits: [], casts: [{ kind: "cancel", casterId: v.casterEntityId }] };
    const keys = fxKeysOf(v.skillId);
    if (keys === undefined || keys.vfx === "" || warning === undefined || v.outcome !== CastOutcome.COMMITTED) return NONE;
    const origin = warning.origin;
    const cue: FxCue = {
      kind: "zone",
      key: keys.vfx,
      sourceId: v.casterEntityId,
      targetIds: [],
      serverTick: tick,
      hostile: hostile(v.casterEntityId),
      durationMs: keys.zoneMs ?? 0,
      area: areaOf(warning),
      ...(origin === undefined ? {} : { origin: { xMm: origin.xMm, yMm: origin.yMm } }),
    };
    return { cues: [cue], hits: [], casts: [] };
  };

  const onDamage = (v: DamageDealt, tick: bigint): CueOutput => {
    const key = fxKeysOf(v.skillId)?.impact ?? config.defaultImpactKey;
    const strength = hitStrengthOf(v.hitWeight, v.critical, key);
    const hits = [{ targetId: v.targetEntityId, sourceId: v.sourceEntityId, strength, critical: v.critical }];
    const at = ctx.positionOf(v.targetEntityId);
    if (at === null) return { cues: [], hits, casts: [] };
    const cue: FxCue = {
      kind: "impact",
      key,
      sourceId: v.sourceEntityId,
      targetIds: [v.targetEntityId],
      serverTick: tick,
      origin: at,
      hostile: hostile(v.sourceEntityId),
    };
    return { cues: [cue], hits, casts: [] };
  };

  return {
    onEvent(event, tick) {
      switch (event.event.case) {
        case "castStarted":
          return onCast(event.event.value, tick);
        case "skillResolved":
          return onResolved(event.event.value, tick);
        case "damageDealt":
          return onDamage(event.event.value, tick);
        default:
          return NONE;
      }
    },
  };
}
