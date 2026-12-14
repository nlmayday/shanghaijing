// 技能文案：四门派每个技能在主文案表里都有名字、说明和效果（名称依据 02_requirements/04§5.2、§6.2、§7.2、§8.2）。
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { hasCopy, lookupCopy as t } from "./index";

const yaml = readFileSync(fileURLToPath(new URL("../../../data/config/skill/skills.yaml", import.meta.url)), "utf8");
const ids = [...new Set([...yaml.matchAll(/^\s*-?\s*id:\s*((?:qmj|zyw|bcd|wly)_\w+)/gmu)].map((m) => m[1] as string))];

describe("技能文案", () => {
  it("配置里有四门派共 32 个技能", () => {
    expect(ids).toHaveLength(32);
  });

  it("每个技能都有名字、说明和效果", () => {
    const missing = ids.flatMap((id) => ["name", "desc", "effect"].map((f) => `loc.skill.${id}.${f}`)).filter((k) => !hasCopy(k));
    expect(missing).toEqual([]);
  });

  it("名字取自设计表", () => {
    expect(t("loc.skill.zyw_a1.name")).toBe("镇岳击");
    expect(t("loc.skill.wly_q2.name")).toBe("万灵同契");
  });
});
