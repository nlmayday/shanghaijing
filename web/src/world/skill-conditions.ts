// C12 客户端预备（总指挥 2026-12-26）：条件技能的禁用原因。条件按与后端商定的草案 SkillDisplay.conditions（字段 26）：
// 持有者（目标或自身）、状态 ID、层数下限、状态分类；全部满足才可放。给了状态 ID 就按 ID 认、分类只作显示，ID 为空才按分类认。
// 只是界面提示（键面禁用与原因），能不能放由服务端判，不满足时服务端回 SKILL_CONDITION_UNMET。
import { StatusCategory } from "../gen/shj/v1/world_combat_pb";
import { hasCopy, lookupCopy } from "../i18n";

export type ConditionHolder = "target" | "self";

export interface SkillCondition {
  readonly holder: ConditionHolder;
  /** 状态 ID（status 表行 id）；空串表示按分类认。 */
  readonly statusId: string;
  /** 层数下限；没给（0）按 1 层。 */
  readonly minStacks: number;
  readonly category: StatusCategory;
}

/** 判条件只看身上效果的这几项（EffectState 的子集）。 */
export interface ConditionEffect {
  readonly statusId: string;
  readonly stacks: number;
  readonly category: StatusCategory;
}

export interface ConditionHolders {
  /** 选中目标身上的效果；没有选中目标为 null（不判目标条件，键面先显示没有目标）。 */
  readonly target: readonly ConditionEffect[] | null;
  readonly self: readonly ConditionEffect[];
}

const needStacks = (c: SkillCondition): number => Math.max(1, c.minStacks);
const matches = (c: SkillCondition, e: ConditionEffect): boolean => (c.statusId !== "" ? e.statusId === c.statusId : e.category === c.category);

function holds(c: SkillCondition, effects: readonly ConditionEffect[]): boolean {
  return effects.some((e) => matches(c, e) && e.stacks >= needStacks(c));
}

/** 第一条没满足的条件；都满足（或没有条件）为 null。 */
export function unmetCondition(conditions: readonly SkillCondition[], on: ConditionHolders): SkillCondition | null {
  for (const c of conditions) {
    const effects = c.holder === "self" ? on.self : on.target;
    if (effects !== null && !holds(c, effects)) return c;
  }
  return null;
}

const CATEGORY_SLUG: Readonly<Partial<Record<StatusCategory, string>>> = {
  [StatusCategory.HARD_CC]: "hard_cc",
  [StatusCategory.ROOT]: "root",
  [StatusCategory.KNOCKBACK]: "knockback",
  [StatusCategory.BEHAVIOR_LIMIT]: "behavior_limit",
  [StatusCategory.SLOW]: "slow",
  [StatusCategory.ANTI_HEAL]: "anti_heal",
  [StatusCategory.DOT]: "dot",
  [StatusCategory.MARK]: "mark",
  [StatusCategory.SHIELD]: "shield",
  [StatusCategory.SUPER_ARMOR]: "super_armor",
  [StatusCategory.BUFF_STAT]: "buff_stat",
  [StatusCategory.SCHOOL_RESOURCE]: "school_resource",
  [StatusCategory.INSTANCE_MECHANIC]: "instance_mechanic",
  [StatusCategory.STAT_DEBUFF]: "stat_debuff",
};

function categoryName(category: StatusCategory): string {
  const slug = CATEGORY_SLUG[category];
  return lookupCopy(slug === undefined ? "loc.ui.skill.condition.category.unspecified" : `loc.ui.skill.condition.category.${slug}`);
}

/** 条件里的状态名：状态名表有就用，没有用分类名兜底，不显示键名。 */
function statusNameOf(c: SkillCondition): string {
  const key = `loc.status.${c.statusId}.name`;
  return c.statusId !== "" && hasCopy(key) ? lookupCopy(key) : categoryName(c.category);
}

/** 键面禁用原因，例如“需要目标带有破绽（1 层）”。 */
export function conditionReason(c: SkillCondition): string {
  const key = c.holder === "self" ? "loc.ui.skill.condition.self" : "loc.ui.skill.condition.target";
  return lookupCopy(key, { status: statusNameOf(c), stacks: needStacks(c) });
}

/** 提示框的一条条件：文案同禁用原因；met 为 null 表示目标条件但没选中目标（不判）。 */
export interface ConditionLine {
  readonly text: string;
  readonly met: boolean | null;
}

/** 提示框的条件行（总指挥 2026-12-29）：每条条件一行，按持有者身上的效果判满足。 */
export function conditionLines(conditions: readonly SkillCondition[], on: ConditionHolders): readonly ConditionLine[] {
  return conditions.map((c) => {
    const effects = c.holder === "self" ? on.self : on.target;
    return { text: conditionReason(c), met: effects === null ? null : holds(c, effects) };
  });
}
