import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { ShapeKind, SkillAimKind, SkillConditionHolder, SkillConditionSchema, SkillDisplaySchema, SkillRecastSchema, SkillTargetRule, StatusCategory } from "../gen/shj/v1/world_combat_pb";
import { attackRangeMmOf, skillDisplayOf } from "./skill-display";

const selfWith = (rangeMm: number) => ({ skills: new Map([["s1", create(SkillDisplaySchema, { skillId: "s1", rangeMm })]]) });

describe("技能显示数据的距离（DEC-2026-131：没有“距离未知”分支）", () => {
  it("下发值照用，0 就是 0 米，不当作不限距离", () => {
    expect(skillDisplayOf(selfWith(0), "s1").rangeM).toBe(0);
    expect(skillDisplayOf(selfWith(9100), "s1").rangeM).toBe(9.1);
    expect(attackRangeMmOf(selfWith(0), "s1")).toBe(0);
  });

  it("只有没有该技能的数据时才不限距离", () => {
    expect(skillDisplayOf(selfWith(5000), "other").rangeM).toBe(Number.POSITIVE_INFINITY);
    expect(skillDisplayOf(null, "s1").rangeM).toBe(Number.POSITIVE_INFINITY);
  });
});

const selfWithSkill = (init: { shape: ShapeKind; aimKind: SkillAimKind }) => ({ skills: new Map([["s1", create(SkillDisplaySchema, { skillId: "s1", ...init })]]) });

describe("攻击技能（安全区禁用口径，与服务端一致：形状不为 NONE，或指定目标）", () => {
  it("有命中形状的是攻击技能", () => {
    expect(skillDisplayOf(selfWithSkill({ shape: ShapeKind.CIRCLE, aimKind: SkillAimKind.SELF }), "s1").offensive).toBe(true);
  });

  it("形状为 NONE 但指定目标的也是攻击技能", () => {
    expect(skillDisplayOf(selfWithSkill({ shape: ShapeKind.NONE, aimKind: SkillAimKind.TARGET }), "s1").offensive).toBe(true);
  });

  it("形状为 NONE 且不指定目标（自身增益、位移）不是攻击技能", () => {
    expect(skillDisplayOf(selfWithSkill({ shape: ShapeKind.NONE, aimKind: SkillAimKind.SELF }), "s1").offensive).toBe(false);
    expect(skillDisplayOf(selfWithSkill({ shape: ShapeKind.NONE, aimKind: SkillAimKind.DIRECTION }), "s1").offensive).toBe(false);
  });

  it("没有该技能的数据时按攻击技能处理（安全区里先禁用，以服务端为准）", () => {
    expect(skillDisplayOf(null, "s1").offensive).toBe(true);
  });
});

// P2-C12 接线（proto 6aa8da07）：目标规则、施放条件、二段释放换成技能事实要的形状。
describe("C12 指向数据", () => {
  const withInit = (init: Record<string, unknown>) => ({ skills: new Map([["s1", create(SkillDisplaySchema, { skillId: "s1", ...init })]]) });

  it("目标规则一一换成客户端规则；旧服务端（UNSPECIFIED）为 unspecified", () => {
    expect(skillDisplayOf(withInit({ targetRule: SkillTargetRule.ALLY_OR_SELF }), "s1").targetRule).toBe("ally_or_self");
    expect(skillDisplayOf(withInit({ targetRule: SkillTargetRule.SELF_AREA }), "s1").targetRule).toBe("self_area");
    expect(skillDisplayOf(withInit({ targetRule: SkillTargetRule.GROUND_POINT }), "s1").targetRule).toBe("ground_point");
    expect(skillDisplayOf(withInit({}), "s1").targetRule).toBe("unspecified");
    expect(skillDisplayOf(null, "s1").targetRule).toBe("unspecified");
  });

  it("施放条件：持有者、状态 ID、层数、分类照搬", () => {
    const conditions = [create(SkillConditionSchema, { holder: SkillConditionHolder.TARGET, statusId: "st_flaw", minStacks: 2, category: StatusCategory.MARK }), create(SkillConditionSchema, { holder: SkillConditionHolder.SELF, category: StatusCategory.SCHOOL_RESOURCE })];
    expect(skillDisplayOf(withInit({ conditions }), "s1").conditions).toEqual([
      { holder: "target", statusId: "st_flaw", minStacks: 2, category: StatusCategory.MARK },
      { holder: "self", statusId: "", minStacks: 0, category: StatusCategory.SCHOOL_RESOURCE },
    ]);
    expect(skillDisplayOf(withInit({}), "s1").conditions).toEqual([]);
  });

  it("二段释放：窗口时长、第二段规则、指向与距离（米）；单段技能为 null", () => {
    const recast = create(SkillRecastSchema, { windowMs: 4000, stage2SkillId: "s1", stage2TargetRule: SkillTargetRule.GROUND_POINT, stage2AimKind: SkillAimKind.GROUND, stage2RangeMm: 12000 });
    expect(skillDisplayOf(withInit({ recast }), "s1").recast).toEqual({ windowMs: 4000, stage2TargetRule: "ground_point", stage2AimKind: "ground", stage2RangeM: 12 });
    expect(skillDisplayOf(withInit({}), "s1").recast).toBeNull();
  });

  it("第二段距离 0 为不限", () => {
    const recast = create(SkillRecastSchema, { windowMs: 4000, stage2TargetRule: SkillTargetRule.SELF, stage2AimKind: SkillAimKind.SELF, stage2RangeMm: 0 });
    expect(skillDisplayOf(withInit({ recast }), "s1").recast?.stage2RangeM).toBe(Number.POSITIVE_INFINITY);
  });
});
