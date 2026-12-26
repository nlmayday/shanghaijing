import { describe, expect, it } from "vitest";
import { ErrorCode } from "../gen/shj/v1/errors_pb";
import { hasCopy, lookupCopy } from "../i18n";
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

  it("条件不满足（SKILL_CONDITION_UNMET，DEC-2026-110①）与目标非法是两种提示，各用自己的文案", () => {
    expect(skillErrorText(ErrorCode.SKILL_CONDITION_UNMET)).toBe(lookupCopy("loc.err.skill_condition_unmet"));
    expect(skillErrorText(ErrorCode.SKILL_INVALID_TARGET)).toBe("无法对该目标施放。");
    expect(skillErrorText(ErrorCode.SKILL_CONDITION_UNMET)).not.toBe(skillErrorText(ErrorCode.SKILL_INVALID_TARGET));
  });

  it("C12：施放者在安全区内、目标在区外（SKILL_TARGET_NOT_IN_SAFE_ZONE = 1023，后端 2026-12-26 定名，生成代码到了再接错误码）先备好文案", () => {
    expect(hasCopy("loc.err.skill_target_not_in_safe_zone")).toBe(true);
    expect(lookupCopy("loc.err.skill_target_not_in_safe_zone")).toBe("你在安全区内，不能对区外目标施放。");
  });

  it("C12：错误码 1023 接到这条文案", () => {
    expect(skillErrorText(ErrorCode.SKILL_TARGET_NOT_IN_SAFE_ZONE)).toBe("你在安全区内，不能对区外目标施放。");
  });

  it("C12：视线被挡沿用 SKILL_NO_LINE_OF_SIGHT（1018）的文案", () => {
    expect(skillErrorText(ErrorCode.SKILL_NO_LINE_OF_SIGHT)).toBe("视线被阻挡。");
  });
});
