// 怪物技能名（总指挥 2026-12-29）：首领条与目标框施法条按 loc.skill.<技能 ID>.name 显示名字，
// 每个在用怪物模板（含精英、稀有、区域妖王）的技能都要有名字。名字取设计表（怪物文档的行为与技能合同、区域妖王阶段）的技能名本身。
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { hasCopy, lookupCopy as t } from "./index";

const yaml = readFileSync(fileURLToPath(new URL("../../../data/config/monster/monster_templates.yaml", import.meta.url)), "utf8");
const skillIds = [...new Set([...yaml.matchAll(/^\s*skill_ids:\s*\[([^\]]*)\]/gmu)].flatMap((m) => (m[1] ?? "").split(",").map((s) => s.trim()).filter((s) => s !== "")))];

// 设计表里找不到名字、等总指挥定临时名的技能（定了就从这里删掉并补文案）。
const AWAITING_NAME = new Set<string>();

describe("怪物技能名", () => {
  it("模板表里读到怪物技能", () => {
    expect(skillIds.length).toBeGreaterThan(20);
    expect(skillIds).toContain("w01_field_m108");
  });

  it("每个怪物技能都有名字", () => {
    const missing = skillIds.filter((id) => !AWAITING_NAME.has(id) && !hasCopy(`loc.skill.${id}.name`));
    expect(missing).toEqual([]);
  });

  it("同一类招式同名：N01 按变体为扑咬、重拳、剑击，N02 为灵弹、短毒、火羽；E01 扇形重击，E02 毒域", () => {
    expect(t("loc.skill.n01_bite_m108.name")).toBe("扑咬");
    expect(t("loc.skill.n01_punch.name")).toBe("重拳");
    expect(t("loc.skill.n01_slash_m104.name")).toBe("剑击");
    expect(t("loc.skill.n02_bolt_m105.name")).toBe("灵弹");
    expect(t("loc.skill.n02_venom.name")).toBe("短毒");
    expect(t("loc.skill.n02_feather_m301.name")).toBe("火羽");
    expect(t("loc.skill.e01_m204.name")).toBe("扇形重击");
    expect(t("loc.skill.w02_miasma_m208.name")).toBe("毒域");
  });

  it("九尾狐王三阶段用总指挥临时文案（2026-12-29）", () => {
    expect(t("loc.skill.w01_fan_m108.name")).toBe("狐尾横扫");
    expect(t("loc.skill.w01_phantom_m108.name")).toBe("狐影分身");
    expect(t("loc.skill.w01_field_m108.name")).toBe("狐火灵域");
  });
});
