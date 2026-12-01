// 世界事件 → 表现提示（P1-F03）：施法开始出施放提示，提交时持续区域出区域提示，伤害出命中提示与受击反馈。
// 只读事件，不改状态层、不算伤害；技能没有表现键时命中走默认键，施放与区域不出。
import type { WorldEvent } from "../../gen/shj/v1/world_pb";
import { CastOutcome, type WarningShape } from "../../gen/shj/v1/world_combat_pb";
import type { HitStrength } from "./anim";
import config from "./fx-config.json";
import { fxKeysOf } from "./skill-fx";
import type { FxArea, FxCue, FxPointMm } from "./types";

export interface HitFact {
  readonly targetId: bigint;
  readonly strength: HitStrength;
}

export interface CueOutput {
  readonly cues: readonly FxCue[];
  readonly hits: readonly HitFact[];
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

const NONE: CueOutput = { cues: [], hits: [] };
const heavyKeys: ReadonlySet<string> = new Set(config.heavyKeys);

function areaOf(w: WarningShape): FxArea {
  return { radiusMm: w.radiusMm, angleMdeg: w.angleMdeg, lengthMm: w.lengthMm, widthMm: w.widthMm };
}

export function createCueBuilder(ctx: CueContext): CueBuilder {
  // 前摇中的预警形状，提交时给持续区域用；按根事件 ID 记。
  const warnings = new Map<bigint, WarningShape>();
  const hostile = (casterId: bigint): boolean => casterId !== ctx.selfId();

  const onCast = (v: Extract<WorldEvent["event"], { case: "castStarted" }>["value"], tick: bigint): CueOutput => {
    if (v.warning !== undefined) warnings.set(v.rootEventId, v.warning);
    const keys = fxKeysOf(v.skillId);
    if (keys === undefined) return NONE;
    const origin = ctx.positionOf(v.casterEntityId) ?? v.warning?.origin;
    const targetPoint = v.targetEntityId === 0n ? undefined : (ctx.positionOf(v.targetEntityId) ?? undefined);
    const o = origin === undefined ? undefined : { xMm: origin.xMm, yMm: origin.yMm };
    const cue: FxCue = {
      kind: "cast",
      key: keys.cast,
      sourceId: v.casterEntityId,
      targetIds: v.targetEntityId === 0n ? [] : [v.targetEntityId],
      serverTick: tick,
      hostile: hostile(v.casterEntityId),
      ...(o === undefined ? {} : { origin: o }),
      ...(targetPoint === undefined ? {} : { targetPoint }),
      ...(v.warning === undefined ? {} : { facingMdeg: v.warning.facing?.angleMdeg ?? 0, area: areaOf(v.warning) }),
    };
    return { cues: [cue], hits: [] };
  };

  const onResolved = (v: Extract<WorldEvent["event"], { case: "skillResolved" }>["value"], tick: bigint): CueOutput => {
    const warning = warnings.get(v.rootEventId);
    warnings.delete(v.rootEventId);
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
    return { cues: [cue], hits: [] };
  };

  const onDamage = (v: Extract<WorldEvent["event"], { case: "damageDealt" }>["value"], tick: bigint): CueOutput => {
    const key = fxKeysOf(v.skillId)?.impact ?? config.defaultImpactKey;
    const strength: HitStrength = v.critical || heavyKeys.has(key) ? "heavy" : "light";
    const hits = [{ targetId: v.targetEntityId, strength }];
    const at = ctx.positionOf(v.targetEntityId);
    if (at === null) return { cues: [], hits };
    const cue: FxCue = {
      kind: "impact",
      key,
      sourceId: v.sourceEntityId,
      targetIds: [v.targetEntityId],
      serverTick: tick,
      origin: at,
      hostile: hostile(v.sourceEntityId),
    };
    return { cues: [cue], hits };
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
