// 功法页视图取自服务端（P2-A09、P2-A09b）：功法列表、被动节点、技能解锁节点与所属功法、槽位开放节点、切换费用与冷却。
// 客户端不算费用与规则，只按当前节点标“未解锁”，按境界阶梯把被动的境界 id 换成该境界的第一个节点。
import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { SkillDisplaySchema } from "../../../gen/shj/v1/world_combat_pb";
import { ManualDisplaySchema, ManualPassiveNodeSchema } from "../../../gen/shj/v1/world_pb";
import { artsViewOf, type ArtsSource } from "./arts-assets";

const skill = (skillId: string, manualId: string, unlockNode: number) => create(SkillDisplaySchema, { skillId, nameKey: `loc.skill.${skillId}.name`, iconId: "", manualId, unlockNode });
const manual = (manualId: string) =>
  create(ManualDisplaySchema, {
    manualId,
    nameKey: `loc.manual.${manualId}.name`,
    iconId: "",
    shallowSkillId: `${manualId}_1`,
    finisherSkillId: `${manualId}_2`,
    passiveNodes: [create(ManualPassiveNodeSchema, { realmId: "lianqi", effectIds: [`${manualId}_lianqi`] }), create(ManualPassiveNodeSchema, { realmId: "zhuji", effectIds: [`${manualId}_zhuji_a`, `${manualId}_zhuji_b`] })],
  });

const SOURCE: ArtsSource = {
  manualId: "sha",
  realmNode: 3,
  manuals: [manual("sha"), manual("qing")],
  slotUnlockNodes: [1, 1, 3, 5],
  equippedSkillIds: ["core_1", "", "sha_1"],
  basicAttackSkillId: "basic",
  unlockedSkillIds: ["basic", "core_1", "sha_1", "qing_1"],
  skills: new Map(
    [skill("basic", "", 1), skill("core_1", "", 1), skill("sha_1", "sha", 3), skill("sha_2", "sha", 5), skill("qing_1", "qing", 3), skill("qing_2", "qing", 5), skill("mystery", "", 0)].map((d) => [d.skillId, d]),
  ),
  cooldowns: new Map([["sha_1", { readyAtUnixMs: 9000, totalMs: 6000 }]]),
  manualSwitch: { readyAtUnixMs: 5000, nextCost: 1200, nextFree: false, currencyId: "spirit_stone", unlockNode: 3 },
};
const effectName = (id: string): string => (id.endsWith("_b") ? "" : `名:${id}`);
const fallback = (node: number): string => `被动@${node}`;

describe("功法页视图（P2-A09b）", () => {
  it("功法列表照服务端顺序；生效中的是当前功法", () => {
    const v = artsViewOf(SOURCE, effectName, fallback);
    expect(v.manuals.map((m) => [m.id, m.active])).toEqual([
      ["sha", true],
      ["qing", false],
    ]);
  });

  // 总指挥 2026-12-26：切换后生效的功法要一眼看到，排第一张，其余照服务端顺序。
  it("生效中的功法排第一张，其余照服务端顺序", () => {
    const v = artsViewOf({ ...SOURCE, manualId: "qing", manuals: [manual("sha"), manual("qing"), manual("xuan")] }, effectName, fallback);
    expect(v.manuals.map((m) => [m.id, m.active])).toEqual([
      ["qing", true],
      ["sha", false],
      ["xuan", false],
    ]);
  });

  it("被动节点：境界 id 换成该境界第一个节点，说明为效果名（多个用顿号连，文案表里没有的略去），按当前节点标解锁", () => {
    const [sha] = artsViewOf(SOURCE, effectName, fallback).manuals;
    expect(sha?.nodes).toEqual([
      { node: 1, text: "名:sha_lianqi", unlocked: true },
      { node: 5, text: "名:sha_zhuji_a", unlocked: false },
    ]);
  });

  it("效果名在文案表里都没有时，这一节点用通用说明，不显示空行或文案键", () => {
    const noNames = artsViewOf(SOURCE, () => "", fallback).manuals[0];
    expect(noNames?.nodes.map((n) => n.text)).toEqual(["被动@1", "被动@5"]);
  });

  it("切换：费用、是否免费、冷却到期与开放节点都取 manual_switch；没下发时费用未知、不当作免费", () => {
    const v = artsViewOf(SOURCE, effectName, fallback);
    expect(v.switchCost).toEqual({ free: false, amount: 1200 });
    expect(v.switchReadyAtMs).toBe(5000);
    expect(v.manualUnlockNode).toBe(3);
    expect(v.realmNode).toBe(3);
    const none = artsViewOf({ ...SOURCE, manualSwitch: null }, effectName, fallback);
    expect(none.switchCost).toEqual({ free: false, amount: null });
    expect(none.switchReadyAtMs).toBeNull();
  });

  it("槽位：数量取 slot_unlock_nodes，节点未到的槽锁住；空串为空槽，位置不变", () => {
    expect(artsViewOf(SOURCE, effectName, fallback).slots).toEqual([
      { skillId: "core_1", unlockNode: null },
      { skillId: null, unlockNode: null },
      { skillId: "sha_1", unlockNode: null },
      { skillId: null, unlockNode: 5 },
    ]);
  });

  it("没下发槽位开放节点时按技能栏长度给槽，都当作已开放", () => {
    expect(artsViewOf({ ...SOURCE, slotUnlockNodes: [] }, effectName, fallback).slots).toHaveLength(3);
  });

  it("可装配技能：不含普攻；未解锁的写解锁节点；冷却按绝对到期时刻；未解锁且没给节点的不列出", () => {
    const skills = artsViewOf(SOURCE, effectName, fallback).skills;
    expect(skills.map((s) => s.id)).toEqual(["core_1", "sha_1", "sha_2", "qing_1", "qing_2"]);
    expect(skills.find((s) => s.id === "sha_2")).toMatchObject({ unlockNode: 5, manualId: "sha" });
    expect(skills.find((s) => s.id === "core_1")).toMatchObject({ unlockNode: null });
    expect(skills.find((s) => s.id === "core_1")?.manualId).toBeUndefined();
    expect(skills.find((s) => s.id === "sha_1")?.readyAtMs).toBe(9000);
  });

  it("规则说明由调用方按服务端拒绝给出，视图本身不带", () => {
    expect(artsViewOf(SOURCE, effectName, fallback).ruleViolation).toBeNull();
  });
});
