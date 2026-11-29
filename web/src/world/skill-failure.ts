// 技能被服务端拒绝时给玩家的原因文案。
import { lookupCopy } from "../i18n";
import { describeError } from "../net";

/**
 * 所有技能错误码（含 DEC-2026-110① 的 SKILL_CONDITION_UNMET）都走错误码文案表，
 * 条件不满足与目标非法是两种玩家提示，不合用。
 */
export function skillErrorText(code: number): string {
  return lookupCopy(describeError(code).copyKey);
}
