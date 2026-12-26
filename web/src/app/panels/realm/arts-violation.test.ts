// P2-A09b：装配被拒（SKILL_LOADOUT_INVALID）时按服务端给的违规种类写明是哪条规则；技能写名字，节点写境界节点名。
import { describe, expect, it } from "vitest";
import { LoadoutViolation } from "../../../gen/shj/v1/asset_pb";
import { realmNodeLabel } from "../../../i18n/realm";
import { loadoutViolationText } from "./arts-violation";

const name = (id: string): string => `【${id}】`;

describe("装配违规说明", () => {
  it("七种违规各有说明，互不相同", () => {
    const all = [
      LoadoutViolation.SLOT_LOCKED,
      LoadoutViolation.SKILL_LOCKED,
      LoadoutViolation.SKILL_NOT_ALLOWED,
      LoadoutViolation.DUPLICATE,
      LoadoutViolation.CURRENT_MANUAL_LIMIT,
      LoadoutViolation.OTHER_MANUAL_LIMIT,
      LoadoutViolation.FINISHER_WRONG_MANUAL,
    ].map((violation) => loadoutViolationText({ violation, skillId: "s", node: 5 }, name));
    expect(all.every((t) => t !== null && t.length > 0)).toBe(true);
    expect(new Set(all).size).toBe(7);
  });

  it("技能未解锁写技能名与解锁节点；槽未开放写开放节点", () => {
    const skillLocked = loadoutViolationText({ violation: LoadoutViolation.SKILL_LOCKED, skillId: "qmj_q2", node: 5 }, name);
    expect(skillLocked).toContain("【qmj_q2】");
    expect(skillLocked).toContain(realmNodeLabel(5));
    expect(loadoutViolationText({ violation: LoadoutViolation.SLOT_LOCKED, skillId: "", node: 9 }, name)).toContain(realmNodeLabel(9));
  });

  it("终结技不属于当前功法：写技能名", () => {
    expect(loadoutViolationText({ violation: LoadoutViolation.FINISHER_WRONG_MANUAL, skillId: "qmj_q2", node: 0 }, name)).toContain("【qmj_q2】");
  });

  it("未标明的违规：没有说明（调用方用错误码的通用文案）", () => {
    expect(loadoutViolationText({ violation: LoadoutViolation.UNSPECIFIED, skillId: "", node: 0 }, name)).toBeNull();
  });
});
