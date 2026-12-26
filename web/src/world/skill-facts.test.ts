// C12 客户端预备（总指挥 2026-12-26）：把目标规则、实体敌我、条件、二段窗口合成技能键要的事实。
// 字段按与后端商定的草案；没有目标规则（旧服务端）时与现在的口径完全一样。只是界面预判，最终由服务端判。
import { describe, expect, it } from "vitest";
import { StatusCategory } from "../gen/shj/v1/world_combat_pb";
import { skillFacts, type FactsContext, type FactsDisplay } from "./skill-facts";

const SELF = 1n;
const BASE: FactsDisplay = { aimKind: "target", rangeM: 5, offensive: true };
const CTX: FactsContext = { selfId: SELF, selected: null, selfEffects: [], recastExpiresAtUnixMs: undefined, serverUnixMs: 10_000 };
const foe = (distM: number) => ({ id: 9n, stance: "hostile" as const, distM, effects: [] });
const friend = (distM: number) => ({ id: 7n, stance: "friendly" as const, distM, effects: [] });

describe("技能键事实：旧服务端（没有目标规则）照现在的口径", () => {
  it("单体技能没选中：缺目标；选中超距：超距；方向技能不看目标", () => {
    expect(skillFacts(BASE, CTX)).toMatchObject({ noTarget: true, outOfRange: false, offensive: true, targetId: null });
    expect(skillFacts(BASE, { ...CTX, selected: foe(6) })).toMatchObject({ noTarget: false, outOfRange: true, targetId: 9n });
    expect(skillFacts({ ...BASE, aimKind: "direction" }, { ...CTX, selected: null })).toMatchObject({ noTarget: false, outOfRange: false });
  });
});

describe("技能键事实：友方目标与默认对自己", () => {
  const heal: FactsDisplay = { ...BASE, targetRule: "ally_or_self", offensive: true };

  it("友方或自己：没选中友方时对自己、不算缺目标、不超距；不算攻击技能（安全区里能放）", () => {
    expect(skillFacts(heal, { ...CTX, selected: foe(2) })).toMatchObject({ noTarget: false, outOfRange: false, targetId: SELF, offensive: false });
  });

  it("友方或自己：选中友方超距时提示超距", () => {
    expect(skillFacts(heal, { ...CTX, selected: friend(9) })).toMatchObject({ targetId: 7n, outOfRange: true });
  });

  it("只能友方：没有友方目标时缺目标，细分原因写需要友方目标", () => {
    expect(skillFacts({ ...heal, targetRule: "ally" }, { ...CTX, selected: foe(2) })).toMatchObject({ noTarget: true, targetBlock: "need_ally", targetId: null });
  });

  it("敌方技能选中明确友方：缺目标，细分原因写需要敌方目标", () => {
    expect(skillFacts({ ...BASE, targetRule: "enemy" }, { ...CTX, selected: friend(2) })).toMatchObject({ noTarget: true, targetBlock: "need_enemy" });
  });

  it("自身、方向、地面点类规则：不看目标，按规则判是否攻击技能（自身不算，方向、地面点照服务端口径）", () => {
    expect(skillFacts({ ...BASE, targetRule: "self" }, CTX)).toMatchObject({ noTarget: false, offensive: false, targetId: null });
    expect(skillFacts({ ...BASE, targetRule: "direction" }, CTX)).toMatchObject({ noTarget: false, offensive: true });
  });
});

describe("技能键事实：条件", () => {
  const cond: FactsDisplay = { ...BASE, targetRule: "enemy", conditions: [{ holder: "target", statusId: "flaw", minStacks: 1, category: StatusCategory.MARK }] };

  it("目标没带破绽：给条件原因；带了：没有原因", () => {
    expect(skillFacts(cond, { ...CTX, selected: foe(2) }).conditionReason).toBe("需要目标带有破绽（1 层）");
    const marked = { ...foe(2), effects: [{ statusId: "flaw", stacks: 1, category: StatusCategory.MARK }] };
    expect(skillFacts(cond, { ...CTX, selected: marked }).conditionReason).toBeNull();
  });

  it("目标是自己（默认对自己）时目标条件看自己身上", () => {
    const selfCond: FactsDisplay = { ...cond, targetRule: "ally_or_self" };
    const mine = [{ statusId: "flaw", stacks: 1, category: StatusCategory.MARK }];
    expect(skillFacts(selfCond, { ...CTX, selfEffects: mine }).conditionReason).toBeNull();
  });
});

describe("技能键事实：二段释放", () => {
  const recast: FactsDisplay = { ...BASE, aimKind: "direction", targetRule: "direction", recast: { windowMs: 4000, stage2TargetRule: "enemy", stage2AimKind: "target", stage2RangeM: 8 } };

  it("窗口开着：剩余时间按 100 毫秒向上取整；第二段的指向与距离改用二段的值", () => {
    const f = skillFacts(recast, { ...CTX, recastExpiresAtUnixMs: 12_250, selected: foe(7) });
    expect(f).toMatchObject({ recastLeftMs: 2300, recastTotalMs: 4000, aimKind: "target", rangeM: 8, targetId: 9n, outOfRange: false });
  });

  it("窗口已过期、没开或服务端时钟未知：当作没开，用第一段的值", () => {
    expect(skillFacts(recast, { ...CTX, recastExpiresAtUnixMs: 9_000 })).toMatchObject({ recastLeftMs: 0, aimKind: "direction" });
    expect(skillFacts(recast, CTX)).toMatchObject({ recastLeftMs: 0 });
    expect(skillFacts(recast, { ...CTX, recastExpiresAtUnixMs: 12_000, serverUnixMs: null })).toMatchObject({ recastLeftMs: 0 });
  });
});
