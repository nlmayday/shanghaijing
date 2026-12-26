import { describe, expect, it } from "vitest";
import { AssetOperation } from "../../gen/shj/v1/asset_types_pb";
import { breakthroughSpec, manualSwitchSpec, skillLoadoutSpec } from "./realm-commands";

const ctx = { requestId: "r-1", configHash: "cfg-1", clientBuild: "test" };

describe("突破命令（B09）", () => {
  it("命令体写目标节点；操作为 REALM_BREAKTHROUGH；没有物品目标", () => {
    const p = breakthroughSpec(5).build(ctx);
    if (p.case !== "assetCommand") throw new Error("not an asset command");
    const c = p.value as unknown as { operation: AssetOperation; targetIds: string[]; body: { case?: string; value?: Record<string, unknown> } };
    expect(c.operation).toBe(AssetOperation.REALM_BREAKTHROUGH);
    expect(c.targetIds).toEqual([]);
    expect(c.body.case).toBe("realmBreakthrough");
    expect(c.body.value).toMatchObject({ targetNode: 5 });
  });

  it("按钮键按目标节点区分", () => {
    expect(breakthroughSpec(5).key).not.toBe(breakthroughSpec(9).key);
  });
});

// P2-A09：功法切换只带功法 ID；技能装配按槽位顺序整份给出，空槽为空串（服务端判定前置与规则，客户端不预判）。
describe("功法切换与技能装配命令（P2-A09）", () => {
  const bodyOf = (spec: ReturnType<typeof manualSwitchSpec>) => {
    const p = spec.build(ctx);
    if (p.case !== "assetCommand") throw new Error("not an asset command");
    return p.value as unknown as { operation: AssetOperation; targetIds: string[]; body: { case?: string; value?: Record<string, unknown> } };
  };
  it("功法切换：操作 MANUAL_SWITCH，命令体带功法 ID；按钮键按功法区分", () => {
    const c = bodyOf(manualSwitchSpec("qmj_qing"));
    expect(c.operation).toBe(AssetOperation.MANUAL_SWITCH);
    expect(c.body.case).toBe("manualSwitch");
    expect(c.body.value).toMatchObject({ manualId: "qmj_qing" });
    expect(manualSwitchSpec("qmj_qing").key).not.toBe(manualSwitchSpec("qmj_sha").key);
  });
  it("技能装配：操作 SKILL_LOADOUT_SET，空槽写空串、位置不变", () => {
    const c = bodyOf(skillLoadoutSpec(["qmj_s1", null, "qmj_a3"]));
    expect(c.operation).toBe(AssetOperation.SKILL_LOADOUT_SET);
    expect(c.body.case).toBe("skillLoadoutSet");
    expect(c.body.value).toMatchObject({ equippedSkillIds: ["qmj_s1", "", "qmj_a3"] });
  });
});
