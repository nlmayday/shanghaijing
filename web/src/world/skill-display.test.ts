import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { SkillDisplaySchema } from "../gen/shj/v1/world_combat_pb";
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
