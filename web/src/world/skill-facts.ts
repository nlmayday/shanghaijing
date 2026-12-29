// C12 客户端预备（总指挥 2026-12-26）：把目标规则、实体敌我、条件、二段窗口合成技能键要的事实（缺目标、超距、
// 是否攻击技能、条件原因、二段剩余时间、施放时带的目标）。字段按与后端商定的草案：SkillDisplay.target_rule（24）、
// recast（25）、conditions（26），SelfState.recast_windows（40），EntityAppearance.stance（25）。生成代码到了以后
// 只在 skill-display.ts 与世界状态里接上这些字段；没有目标规则（旧服务端）时与现在的口径完全一样。
// 只是界面预判，能不能放、对谁放最终由服务端判。
import type { SkillAimKind } from "../app/panels/hud/skill-types";
import { conditionLines, conditionReason, unmetCondition, type ConditionEffect, type ConditionLine, type SkillCondition } from "./skill-conditions";
import { resolveSkillTarget, type SkillTargetRule, type Stance, type TargetBlock } from "./skill-target";

/** 二段释放（草案 SkillRecast）：第二段是同一个技能 ID 在窗口内再次提交。 */
export interface SkillRecast {
  readonly windowMs: number;
  readonly stage2TargetRule: SkillTargetRule;
  readonly stage2AimKind: SkillAimKind;
  readonly stage2RangeM: number;
}

export interface FactsDisplay {
  readonly aimKind: SkillAimKind;
  readonly rangeM: number;
  /** 旧口径的攻击技能判断（命中形状不为 NONE 或指定目标）；没有目标规则时照用。 */
  readonly offensive: boolean;
  readonly targetRule?: SkillTargetRule;
  readonly conditions?: readonly SkillCondition[];
  readonly recast?: SkillRecast | null;
}

export interface FactsCandidate {
  readonly id: bigint;
  readonly stance: Stance;
  /** 与自己的距离，米。 */
  readonly distM: number;
  readonly effects: readonly ConditionEffect[];
}

export interface FactsContext {
  readonly selfId: bigint;
  readonly selected: FactsCandidate | null;
  readonly selfEffects: readonly ConditionEffect[];
  /** 这个技能二段窗口的到期时刻（服务端 Unix 毫秒）；窗口没开不给。 */
  readonly recastExpiresAtUnixMs: number | undefined;
  /** 服务端 Unix 毫秒的估计；未知为 null（二段窗口按没开算）。 */
  readonly serverUnixMs: number | null;
}

export interface SkillFacts {
  readonly aimKind: SkillAimKind;
  readonly rangeM: number;
  readonly noTarget: boolean;
  readonly targetBlock?: "need_ally" | "need_enemy";
  readonly outOfRange: boolean;
  readonly offensive: boolean;
  readonly conditionReason: string | null;
  /** 提示框的条件行（每条条件一行，带满足与否）。 */
  readonly conditionLines: readonly ConditionLine[];
  readonly recastLeftMs: number;
  readonly recastTotalMs: number;
  /** 施放时带的目标实体；不需要目标或缺目标为 null。 */
  readonly targetId: bigint | null;
}

/** 二段剩余时间按这个粒度向上取整，与冷却一样避免每帧重渲染。 */
const RECAST_STEP_MS = 100;
const NOT_OFFENSIVE: ReadonlySet<SkillTargetRule> = new Set(["ally", "ally_or_self", "self"]);

function offensiveOf(rule: SkillTargetRule, legacy: boolean): boolean {
  if (rule === "enemy") return true;
  return NOT_OFFENSIVE.has(rule) ? false : legacy;
}

function recastLeft(d: FactsDisplay, ctx: FactsContext): number {
  if (!d.recast || ctx.recastExpiresAtUnixMs === undefined || ctx.serverUnixMs === null) return 0;
  const raw = ctx.recastExpiresAtUnixMs - ctx.serverUnixMs;
  return raw <= 0 ? 0 : Math.ceil(raw / RECAST_STEP_MS) * RECAST_STEP_MS;
}

interface Stage {
  readonly rule: SkillTargetRule;
  readonly aimKind: SkillAimKind;
  readonly rangeM: number;
}

/** 没有目标规则的旧口径：单体技能要选中目标。 */
function legacyTarget(stage: Stage, selected: FactsCandidate | null): ReturnType<typeof resolveSkillTarget> {
  if (stage.aimKind !== "target") return { kind: "untargeted" };
  return selected === null ? { kind: "none", reason: "no_target" } : { kind: "entity", id: selected.id };
}

const blockOf = (reason: TargetBlock): SkillFacts["targetBlock"] => (reason === "no_target" ? undefined : reason);

export function skillFacts(d: FactsDisplay, ctx: FactsContext): SkillFacts {
  const left = recastLeft(d, ctx);
  const open = left > 0 && d.recast;
  const stage: Stage = open ? { rule: d.recast.stage2TargetRule, aimKind: d.recast.stage2AimKind, rangeM: d.recast.stage2RangeM } : { rule: d.targetRule ?? "unspecified", aimKind: d.aimKind, rangeM: d.rangeM };
  const target = stage.rule === "unspecified" ? legacyTarget(stage, ctx.selected) : resolveSkillTarget(stage.rule, ctx.selected, ctx.selfId);
  const targetId = target.kind === "entity" || target.kind === "self" ? target.id : null;
  const onSelf = targetId === ctx.selfId;
  const distM = targetId !== null && !onSelf && ctx.selected !== null ? ctx.selected.distM : 0;
  const targetEffects = onSelf ? ctx.selfEffects : targetId !== null && ctx.selected !== null ? ctx.selected.effects : null;
  const holders = { target: targetEffects, self: ctx.selfEffects };
  const unmet = unmetCondition(d.conditions ?? [], holders);
  const block = target.kind === "none" ? blockOf(target.reason) : undefined;
  return {
    aimKind: stage.aimKind,
    rangeM: stage.rangeM,
    noTarget: target.kind === "none",
    ...(block !== undefined ? { targetBlock: block } : {}),
    outOfRange: targetId !== null && distM > stage.rangeM,
    offensive: offensiveOf(stage.rule, d.offensive),
    conditionReason: unmet === null ? null : conditionReason(unmet),
    conditionLines: conditionLines(d.conditions ?? [], holders),
    recastLeftMs: left,
    recastTotalMs: d.recast?.windowMs ?? 0,
    targetId,
  };
}
