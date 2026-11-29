// 技能被服务端拒绝时给玩家的原因文案。
import { ErrorCode } from "../gen/shj/v1/common_pb";
import { lookupCopy, type CopyKey } from "../i18n";
import { describeError } from "../net";

/**
 * SKILL_CONDITION_UNMET（DEC-2026-110①，追魂剑等“目标须带破绽”的条件不满足）在分支 s/P1-S04-S06 上，
 * 还没进 main 的生成代码。现在服务端用 SKILL_INVALID_TARGET 表达，沿用它的文案；
 * 码进生成代码后：这里按真正的码取值，文案换成随码一起加进错误码文案表的 loc.err.skill_condition_unmet
 * （i18n/errors.ts 的映射必须覆盖每个错误码，到时会一并补上）。
 * 现在不另加文案键，是因为主文案表在首屏包里，多一个键就让首屏超出 57.3 KB。
 */
const conditionUnmetCode: number | null = (ErrorCode as unknown as Readonly<Record<string, number | undefined>>)["SKILL_CONDITION_UNMET"] ?? null;
const CONDITION_UNMET_COPY: CopyKey = "loc.err.skill_invalid_target";

export function skillErrorText(code: number): string {
  if (conditionUnmetCode !== null && code === conditionUnmetCode) return lookupCopy(CONDITION_UNMET_COPY);
  return lookupCopy(describeError(code).copyKey);
}
