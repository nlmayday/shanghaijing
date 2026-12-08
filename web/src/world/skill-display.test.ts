import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { ShapeKind, SkillAimKind, SkillDisplaySchema } from "../gen/shj/v1/world_combat_pb";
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
