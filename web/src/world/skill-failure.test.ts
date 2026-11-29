import { describe, expect, it } from "vitest";
import { ErrorCode } from "../gen/shj/v1/common_pb";
import { lookupCopy } from "../i18n";
import { skillErrorText } from "./skill-failure";

describe("技能被拒的原因文案", () => {
  it("已有的技能错误码走错误码文案表", () => {
    expect(skillErrorText(ErrorCode.SKILL_ON_COOLDOWN)).toBe("技能冷却中。");
    expect(skillErrorText(ErrorCode.SKILL_OUT_OF_RANGE)).toBe("目标超出施放距离。");
    expect(skillErrorText(ErrorCode.SKILL_ACTION_LOCKED)).toBe("当前动作中无法施放。");
  });

  it("未知错误码给通用文案，不抛错", () => {
    expect(skillErrorText(999_999)).toBe(lookupCopy("loc.err.unknown"));
  });

  it("SKILL_CONDITION_UNMET（DEC-2026-110①）的码还没进生成代码：现在用 SKILL_INVALID_TARGET 兜底；码进生成代码后改用它", () => {
    // 这条测试在码合入生成代码时会失败，提醒把 skill-failure.ts 里 CONDITION_UNMET 分支的文案换成
    // loc.err.skill_condition_unmet，并把本测试改成断言该码得到这条文案。
    expect("SKILL_CONDITION_UNMET" in ErrorCode).toBe(false);
    expect(skillErrorText(ErrorCode.SKILL_INVALID_TARGET)).toBe("无法对该目标施放。");
  });
});
