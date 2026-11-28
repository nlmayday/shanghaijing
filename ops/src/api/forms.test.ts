import { describe, expect, it } from "vitest";
import { PAGES, pageById } from "../app/pages";
import { encodeForm, FormError, type FieldKind } from "./forms";

const SAMPLE: Readonly<Record<FieldKind, string>> = {
  int: "3",
  percent: "12.5",
  ratio: "1.5",
  seconds: "1.2",
  micro: "1.05",
  hours: "1.5",
  text: "x",
  bool: "true",
  enum: "x",
  textList: "a, b",
  secondsList: "0, 1.5",
  recoveryEvents: "0@20, 1@15",
  affixList: "lifesteal:3",
  attrSources: "CRIT_CHANCE P 58%; CRIT_CHANCE C 25%",
  soulParents: "s1:fan:1.00:zhuji:WILD",
};
const ENUM_LISTS: Readonly<Record<string, string>> = {
  bands: "BUILD_BAND_G1, BUILD_BAND_G3",
  modes: "MATRIX_MODE_PVE, MATRIX_MODE_PVP",
  targetModes: "TARGET_MODE_SINGLE",
  reports: "IMPACT_REPORT_GRADUATION, IMPACT_REPORT_ECONOMY",
};

describe("表单编码成 P0-S06 请求体", () => {
  it("伤害页：试玩清单第 2 步的输入", () => {
    const body = encodeForm(pageById("damage"), {
      sceneType: "PVE",
      "attacker.attackMin": "100",
      "attacker.attackMax": "100",
      "attacker.critMultBps": "150",
      "target.defense": "60",
      "target.k": "100",
      "skill.coefficientFp": "1.5",
      "skill.flatDamage": "20",
      "skill.blockable": "false",
    }, { seed: "7", overrides: [] });
    expect(body).toEqual({
      ctx: { seed: "7" },
      sceneType: "PVE",
      attacker: { attackMin: "100", attackMax: "100", critMultBps: 15000 },
      target: { defense: "60", k: "100" },
      skill: { coefficientFp: 15000, flatDamage: "20" },
    });
  });

  it("控制页：秒换毫秒、百分比换万分比", () => {
    const body = encodeForm(pageById("control"), { drGroup: "HARD", baseDurationMs: "1.2", tenacityBps: "20", applyOffsetsMs: "0, 1, 2, 3" });
    expect(body).toEqual({ drGroup: "HARD", baseDurationMs: "1200", tenacityBps: 2000, applyOffsetsMs: ["0", "1000", "2000", "3000"] });
  });

  it("治疗页：五秒恢复预算的事件序列", () => {
    const body = encodeForm(pageById("heal"), { sceneType: "PVP", targetMaxHp: "10000", recoveryEvents: "0@20, 1@15" });
    expect(body.recoveryEvents).toEqual([
      { kind: "RECOVERY_KIND_HEAL", amountMaxHpBps: 2000 }, // offsetMs 为 0，protojson 省略
      { offsetMs: "1000", kind: "RECOVERY_KIND_HEAL", amountMaxHpBps: 1500 },
    ]);
  });

  it("参数覆盖进 ctx.overrides，空行忽略", () => {
    const body = encodeForm(pageById("loot"), { node: "1" }, {
      seed: "",
      overrides: [{ key: "row:loot/loot_profiles/normal/equipment_roll_bps", value: "300" }, { key: " ", value: "" }],
    });
    expect(body.ctx).toEqual({ overrides: [{ key: "row:loot/loot_profiles/normal/equipment_roll_bps", value: "300" }] });
  });

  it("每一页的每个字段都能编码并通过协议校验", () => {
    for (const page of PAGES) {
      const values: Record<string, string> = {};
      for (const fld of page.fields) {
        values[fld.path] = ENUM_LISTS[fld.path] ?? (fld.kind === "enum" && fld.options?.[0] ? fld.options[0] : SAMPLE[fld.kind]);
      }
      expect(() => encodeForm(page, values, { seed: "1", overrides: [] }), page.id).not.toThrow();
    }
  });

  it("成长时间：小时换算成毫秒，百分比换算成万分比", () => {
    const body = encodeForm(pageById("growth"), { dailyEffectiveMs: "1.5", manualShareBps: "100", offlineMeditation: "true", targetNode: "20" });
    expect(body.dailyEffectiveMs).toBe("5400000");
    expect(body.manualShareBps).toBe(10000);
    expect(body.offlineMeditation).toBe(true);
    expect(body.targetNode).toBe(20);
  });

  it("毕业周期：档位列表与交易参与率；覆盖差异页带覆盖项", () => {
    const body = encodeForm(pageById("graduation"), { bands: "BUILD_BAND_G2 BUILD_BAND_G3", tradeParticipationBps: "40", dailyEffectiveMs: "2" });
    expect(body.bands).toEqual(["BUILD_BAND_G2", "BUILD_BAND_G3"]);
    expect(body.tradeParticipationBps).toBe(4000);
    expect(body.dailyEffectiveMs).toBe("7200000");
    const impact = encodeForm(pageById("impact"), { reports: "IMPACT_REPORT_GRADUATION" }, {
      seed: "1",
      overrides: [{ key: "param:LOOT-LOOT-PROFILES-V1/normal.equip_bps", value: "300" }],
    });
    expect(impact.reports).toEqual(["IMPACT_REPORT_GRADUATION"]);
    expect(impact.ctx).toEqual({ seed: "1", overrides: [{ key: "param:LOOT-LOOT-PROFILES-V1/normal.equip_bps", value: "300" }] });
  });

  it("非法输入报出字段", () => {
    expect(() => encodeForm(pageById("damage"), { "attacker.critChanceBps": "12.345" })).toThrow(FormError);
    expect(() => encodeForm(pageById("damage"), { "target.defense": "六十" })).toThrow(FormError);
    expect(() => encodeForm(pageById("heal"), { recoveryEvents: "0@abc" })).toThrow(FormError);
    expect(() => encodeForm(pageById("match"), { band: "NOPE" })).toThrow(FormError);
  });
});
