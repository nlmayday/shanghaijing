// C12 客户端预备（总指挥 2026-12-26）：按技能的目标规则（SkillDisplay.target_rule，草案字段 24）和实体敌我
// （EntityAppearance.stance，草案字段 25，服务端按观察者算）决定施放时带哪个目标。只是界面预判，最终由服务端校验。
import { describe, expect, it } from "vitest";
import { GroundAreaStance } from "../gen/shj/v1/world_combat_pb";
import { allyOfEntity, allyOfStance, resolveSkillTarget, type TargetCandidate } from "./skill-target";

const SELF = 1n;
const friend: TargetCandidate = { id: 7n, stance: "friendly" };
const foe: TargetCandidate = { id: 9n, stance: "hostile" };
const neutral: TargetCandidate = { id: 11n, stance: "neutral" };
const unknown: TargetCandidate = { id: 13n, stance: "unknown" };

describe("技能施放目标", () => {
  it("友方技能（ALLY）：选中友方就对它放；没选中或选中敌方时没有目标，原因写需要友方目标", () => {
    expect(resolveSkillTarget("ally", friend, SELF)).toEqual({ kind: "entity", id: 7n });
    expect(resolveSkillTarget("ally", null, SELF)).toEqual({ kind: "none", reason: "need_ally" });
    expect(resolveSkillTarget("ally", foe, SELF)).toEqual({ kind: "none", reason: "need_ally" });
  });

  it("友方或自己（ALLY_OR_SELF）：选中友方对它放，否则默认对自己", () => {
    expect(resolveSkillTarget("ally_or_self", friend, SELF)).toEqual({ kind: "entity", id: 7n });
    expect(resolveSkillTarget("ally_or_self", null, SELF)).toEqual({ kind: "self", id: SELF });
    expect(resolveSkillTarget("ally_or_self", foe, SELF)).toEqual({ kind: "self", id: SELF });
    expect(resolveSkillTarget("ally_or_self", neutral, SELF)).toEqual({ kind: "self", id: SELF });
  });

  it("选中的是自己：友方技能对自己放", () => {
    const me: TargetCandidate = { id: SELF, stance: "friendly" };
    expect(resolveSkillTarget("ally", me, SELF)).toEqual({ kind: "entity", id: SELF });
  });

  it("敌方技能（ENEMY）：选中明确友方时没有目标（需要敌方目标）；敌方、中立、敌我未知照常放，由服务端判", () => {
    expect(resolveSkillTarget("enemy", foe, SELF)).toEqual({ kind: "entity", id: 9n });
    expect(resolveSkillTarget("enemy", neutral, SELF)).toEqual({ kind: "entity", id: 11n });
    expect(resolveSkillTarget("enemy", unknown, SELF)).toEqual({ kind: "entity", id: 13n });
    expect(resolveSkillTarget("enemy", friend, SELF)).toEqual({ kind: "none", reason: "need_enemy" });
    expect(resolveSkillTarget("enemy", null, SELF)).toEqual({ kind: "none", reason: "no_target" });
  });

  it("没有目标规则（旧服务端，UNSPECIFIED）：和现在一样，有选中就放、不看敌我", () => {
    expect(resolveSkillTarget("unspecified", friend, SELF)).toEqual({ kind: "entity", id: 7n });
    expect(resolveSkillTarget("unspecified", null, SELF)).toEqual({ kind: "none", reason: "no_target" });
  });

  it("方向、地面点、自身、自身范围：不需要目标", () => {
    for (const rule of ["direction", "ground_point", "self", "self_area"] as const) {
      expect(resolveSkillTarget(rule, foe, SELF)).toEqual({ kind: "untargeted" });
    }
  });
});

describe("敌我 → 特效调淡的三态", () => {
  it("友方为队友、敌方为敌方；中立与未知按没有敌我数据处理（照现在的调淡口径）", () => {
    expect(allyOfStance("friendly")).toBe(true);
    expect(allyOfStance("hostile")).toBe(false);
    expect(allyOfStance("neutral")).toBeNull();
    expect(allyOfStance("unknown")).toBeNull();
  });
});

// P2-C12 接线：特效调淡按实体外观的敌我（EntityAppearance.stance）。
describe("实体 → 特效调淡的三态", () => {
  const entities = new Map([
    [1n, { stance: GroundAreaStance.FRIENDLY }],
    [2n, { stance: GroundAreaStance.HOSTILE }],
    [3n, { stance: GroundAreaStance.UNSPECIFIED }],
  ]);
  it("友方 true、敌方 false、未知与不在视野 null", () => {
    expect([1n, 2n, 3n, 9n].map((id) => allyOfEntity(entities, id))).toEqual([true, false, null, null]);
  });
});
