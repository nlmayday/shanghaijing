// 技能的显示与指向数据：只把服务端在 SelfState.skills 下发的值（DEC-2026-121、ISS-159）换成米与界面用的种类，
// 客户端不读 data/config，也不留数值副本；距离、耗费、条件仍由服务端最终判定。
import type { SkillAimKind, SkillShape } from "../app/panels/hud/skill-types";
import { ShapeKind, SkillAimKind as ProtoAimKind, SkillConditionHolder, SkillMovement, SkillTargetRule as ProtoTargetRule, type SkillDisplay as ProtoSkillDisplay, type SkillRecast as ProtoRecast } from "../gen/shj/v1/world_combat_pb";
import type { SelfStatus } from "../state/world";
import type { SkillCondition } from "./skill-conditions";
import type { SkillRecast } from "./skill-facts";
import type { SkillTargetRule } from "./skill-target";

export interface SkillDisplay {
  readonly skillId: string;
  /** 技能名文案键；服务端没给时为空串。 */
  readonly nameKey: string;
  readonly aimKind: SkillAimKind;
  readonly shape: SkillShape;
  /** 攻击技能（安全区内禁用）：与服务端施放校验同一口径，命中形状不为 NONE 或指定目标。 */
  readonly offensive: boolean;
  /** 施放距离（米），照服务端下发值（DEC-2026-131：0 不再表示未知）；没有该技能的数据时为无穷大。 */
  readonly rangeM: number;
  readonly cost: number;
  readonly resourceId: string;
  /** 基础冷却（毫秒，服务端 SkillDisplay.cooldown_ms，只用于提示显示；实际冷却以冷却条目为准）。 */
  readonly baseCooldownMs: number;
  /** 以下为技能提示用（S07c 字段 15–20）。known 为 false 表示服务端没有该技能的显示数据。 */
  readonly known: boolean;
  readonly descriptionKey: string;
  /** 伤害类型原值（配置 damage_type）；不造成伤害为空串。 */
  readonly damageType: string;
  readonly windupMs: number;
  readonly effectSummaryKey: string;
  /** 服务端按当前属性算出的预计伤害；都为 0 表示不造成直接伤害。 */
  readonly damageMin: number;
  readonly damageMax: number;
  /** 原始目标规则（P2-C12，SkillDisplay.target_rule）；旧服务端为 unspecified，按 aimKind 的旧口径。 */
  readonly targetRule: SkillTargetRule;
  /** 施放条件（P2-C12，只用于键面禁用与原因）；没有为空。 */
  readonly conditions: readonly SkillCondition[];
  /** 二段释放的第二段（P2-C12）；单段技能为 null。 */
  readonly recast: SkillRecast | null;
}

const MM_PER_M = 1000;
const MDEG_PER_DEG = 1000;

function aimOf(kind: ProtoAimKind): SkillAimKind {
  switch (kind) {
    case ProtoAimKind.DIRECTION:
      return "direction";
    case ProtoAimKind.GROUND:
      return "ground";
    case ProtoAimKind.SELF:
      return "self";
    default:
      return "target";
  }
}

function shapeOf(d: ProtoSkillDisplay): SkillShape {
  if (d.movement === SkillMovement.DASH) return { kind: "dash", lengthM: d.rangeMm / MM_PER_M };
  switch (d.shape) {
    case ShapeKind.CIRCLE:
      return { kind: "circle", radiusM: d.radiusMm / MM_PER_M };
    case ShapeKind.SECTOR:
      return { kind: "sector", radiusM: d.radiusMm / MM_PER_M, angleDeg: d.angleMdeg / MDEG_PER_DEG };
    case ShapeKind.RECT:
      return { kind: "rect", lengthM: d.lengthMm / MM_PER_M, widthM: d.widthMm / MM_PER_M };
    default:
      return { kind: "single" };
  }
}

const TARGET_RULES: Readonly<Record<ProtoTargetRule, SkillTargetRule>> = {
  [ProtoTargetRule.UNSPECIFIED]: "unspecified",
  [ProtoTargetRule.ENEMY]: "enemy",
  [ProtoTargetRule.ALLY]: "ally",
  [ProtoTargetRule.ALLY_OR_SELF]: "ally_or_self",
  [ProtoTargetRule.DIRECTION]: "direction",
  [ProtoTargetRule.GROUND_POINT]: "ground_point",
  [ProtoTargetRule.SELF]: "self",
  [ProtoTargetRule.SELF_AREA]: "self_area",
};

/** 新服务端加了没见过的规则值时按旧口径（unspecified），不猜。 */
const ruleOf = (r: ProtoTargetRule): SkillTargetRule => TARGET_RULES[r] ?? "unspecified";

/** 距离 0 为不限或未配置（SkillRecast.stage2_range_mm 的约定）。 */
const stageRangeM = (mm: number): number => (mm === 0 ? Number.POSITIVE_INFINITY : mm / MM_PER_M);

function recastOf(r: ProtoRecast | undefined): SkillRecast | null {
  if (r === undefined) return null;
  return { windowMs: r.windowMs, stage2TargetRule: ruleOf(r.stage2TargetRule), stage2AimKind: aimOf(r.stage2AimKind), stage2RangeM: stageRangeM(r.stage2RangeMm) };
}

function conditionsOf(d: ProtoSkillDisplay): SkillCondition[] {
  return d.conditions.map((c) => ({ holder: c.holder === SkillConditionHolder.SELF ? "self" : "target", statusId: c.statusId, minStacks: c.minStacks, category: c.category }));
}

/** 服务端下发的一条技能显示数据 → 界面用的形状（米、度）。 */
export function displayFromProto(d: ProtoSkillDisplay): SkillDisplay {
  return {
    skillId: d.skillId,
    nameKey: d.nameKey,
    aimKind: aimOf(d.aimKind),
    shape: shapeOf(d),
    offensive: d.shape !== ShapeKind.NONE || d.aimKind === ProtoAimKind.TARGET,
    rangeM: d.rangeMm / MM_PER_M,
    cost: Number(d.cost),
    resourceId: d.resourceId,
    baseCooldownMs: d.cooldownMs,
    known: true,
    descriptionKey: d.descriptionKey,
    damageType: d.damageType,
    windupMs: d.windupMs,
    effectSummaryKey: d.effectSummaryKey,
    damageMin: Number(d.damageMin),
    damageMax: Number(d.damageMax),
    targetRule: ruleOf(d.targetRule),
    conditions: conditionsOf(d),
    recast: recastOf(d.recast),
  };
}

/** 服务端没下发该技能的数据：按单体处理，不限距离、耗费为 0（不提示），由服务端判定。 */
function unknownDisplay(skillId: string): SkillDisplay {
  return { skillId, nameKey: "", aimKind: "target", shape: { kind: "single" }, offensive: true, rangeM: Number.POSITIVE_INFINITY, cost: 0, resourceId: "", baseCooldownMs: 0, known: false, descriptionKey: "", damageType: "", windupMs: 0, effectSummaryKey: "", damageMin: 0, damageMax: 0, targetRule: "unspecified", conditions: [], recast: null };
}

/** 从自身状态取一个技能的显示数据。 */
export function skillDisplayOf(self: Pick<SelfStatus, "skills"> | null, skillId: string): SkillDisplay {
  const d = self?.skills.get(skillId);
  return d === undefined ? unknownDisplay(skillId) : displayFromProto(d);
}

/** 普攻追击用的合法距离（毫米），取下发的 range_mm；没有该技能的数据时为无穷大（不追击直接提交）。 */
export function attackRangeMmOf(self: Pick<SelfStatus, "skills"> | null, skillId: string): number {
  return skillDisplayOf(self, skillId).rangeM * MM_PER_M;
}
