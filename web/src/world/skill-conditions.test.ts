// C12 客户端预备（总指挥 2026-12-26）：条件技能的禁用原因。条件按草案 SkillDisplay.conditions（字段 26，全部满足才可放）：
// 给了 status_id 就按状态 ID 认，category 只作显示；status_id 为空才按分类认。原因文案由客户端用状态名表加层数拼。
import { describe, expect, it } from "vitest";
import { StatusCategory } from "../gen/shj/v1/world_combat_pb";
import { conditionLines, conditionReason, unmetCondition, type ConditionEffect, type SkillCondition } from "./skill-conditions";

const flaw = (stacks: number): ConditionEffect => ({ statusId: "flaw", stacks, category: StatusCategory.MARK });
const NEED_FLAW: SkillCondition = { holder: "target", statusId: "flaw", minStacks: 1, category: StatusCategory.MARK };

describe("条件技能是否满足", () => {
  it("目标带够层数的指定状态：满足（qmj_s2 = 目标带破绽 1 层）", () => {
    expect(unmetCondition([NEED_FLAW], { target: [flaw(1)], self: [] })).toBeNull();
  });

  it("目标没有该状态或层数不够：不满足，返回第一条没满足的条件", () => {
    expect(unmetCondition([NEED_FLAW], { target: [], self: [] })).toBe(NEED_FLAW);
    const two = { ...NEED_FLAW, minStacks: 2 };
    expect(unmetCondition([two], { target: [flaw(1)], self: [] })).toBe(two);
  });

  it("给了状态 ID 时只认 ID，分类相同的别的状态不算", () => {
    const other: ConditionEffect = { statusId: "mark_other", stacks: 3, category: StatusCategory.MARK };
    expect(unmetCondition([NEED_FLAW], { target: [other], self: [] })).toBe(NEED_FLAW);
  });

  it("状态 ID 为空时按分类认", () => {
    const anySlow: SkillCondition = { holder: "target", statusId: "", minStacks: 1, category: StatusCategory.SLOW };
    expect(unmetCondition([anySlow], { target: [{ statusId: "slow", stacks: 1, category: StatusCategory.SLOW }], self: [] })).toBeNull();
    expect(unmetCondition([anySlow], { target: [flaw(5)], self: [] })).toBe(anySlow);
  });

  it("自身条件看自己身上；全部条件都满足才可放", () => {
    const selfBuff: SkillCondition = { holder: "self", statusId: "focus", minStacks: 1, category: StatusCategory.BUFF_STAT };
    const focus: ConditionEffect = { statusId: "focus", stacks: 1, category: StatusCategory.BUFF_STAT };
    expect(unmetCondition([NEED_FLAW, selfBuff], { target: [flaw(1)], self: [focus] })).toBeNull();
    expect(unmetCondition([NEED_FLAW, selfBuff], { target: [flaw(1)], self: [] })).toBe(selfBuff);
  });

  it("没有选中目标时不判目标条件（技能键先显示“没有目标”）", () => {
    expect(unmetCondition([NEED_FLAW], { target: null, self: [] })).toBeNull();
  });

  it("层数下限没给（0）按 1 层算", () => {
    const zero = { ...NEED_FLAW, minStacks: 0 };
    expect(unmetCondition([zero], { target: [], self: [] })).toBe(zero);
    expect(unmetCondition([zero], { target: [flaw(1)], self: [] })).toBeNull();
  });
});

describe("条件不满足的原因文案", () => {
  it("按状态名表拼：需要目标带有破绽（1 层）", () => {
    expect(conditionReason({ ...NEED_FLAW, statusId: "stun" })).toBe("需要目标带有眩晕（1 层）");
  });

  it("自身条件写“自身”", () => {
    expect(conditionReason({ holder: "self", statusId: "stun", minStacks: 2, category: StatusCategory.HARD_CC })).toBe("需要自身带有眩晕（2 层）");
  });

  it("按分类的条件用分类名", () => {
    expect(conditionReason({ holder: "target", statusId: "", minStacks: 1, category: StatusCategory.SLOW })).toBe("需要目标带有减速类状态（1 层）");
  });

  it("状态名表里还没有的状态：用分类名兜底，不显示键名", () => {
    expect(conditionReason({ holder: "target", statusId: "brand_new", minStacks: 1, category: StatusCategory.MARK })).toBe("需要目标带有印记类状态（1 层）");
  });
});

// 总指挥 2026-12-29：提示框列出施放条件，每条带“满足、不满足、不知道（没选目标）”，不满足标警示色。
describe("提示框的条件行", () => {
  it("每条条件一行，文案同禁用原因；按持有者身上效果判满足", () => {
    expect(conditionLines([NEED_FLAW], { target: [flaw(1)], self: [] })).toEqual([{ text: conditionReason(NEED_FLAW), met: true }]);
    expect(conditionLines([NEED_FLAW], { target: [], self: [] })).toEqual([{ text: conditionReason(NEED_FLAW), met: false }]);
  });
  it("目标条件在没选中目标时不判（met 为 null）；没有条件时没有行", () => {
    expect(conditionLines([NEED_FLAW], { target: null, self: [] })[0]?.met).toBeNull();
    expect(conditionLines([], { target: [], self: [] })).toEqual([]);
  });
});
