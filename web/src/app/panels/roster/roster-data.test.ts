import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { hasCopy } from "../../../i18n";
import { advisoryNameIssue, CLASS_IDS, classView, NAME_RULES, nameLength, realmNodeName } from "./roster-data";

const config = (path: string): string => readFileSync(fileURLToPath(new URL(`../../../../../data/config/${path}`, import.meta.url)), "utf8");

describe("门派与名称规则与配置一致", () => {
  it("门派 ID 与 classes.yaml 完全一致（顺序按配置）", () => {
    const ids = [...config("class/classes.yaml").matchAll(/^- id: (\w+)$/gmu)].map((m) => m[1]);
    expect([...CLASS_IDS]).toEqual(ids);
  });

  it("名称长度范围与 account/names.yaml 一致", () => {
    const min = Number(/name_min_chars: (\d+)/u.exec(config("account/names.yaml"))?.[1]);
    const max = Number(/name_max_chars: (\d+)/u.exec(config("account/names.yaml"))?.[1]);
    expect(NAME_RULES).toEqual({ minChars: min, maxChars: max });
  });

  it("每个门派有名称、定位、攻击距离、操作复杂度、团队作用五条文案", () => {
    for (const id of CLASS_IDS) {
      for (const field of ["name", "role", "range", "complexity", "team"]) {
        expect(hasCopy(`loc.class.${id}.${field}`), `${id}.${field}`).toBe(true);
      }
      const v = classView(id);
      expect(new Set([v.role, v.range, v.complexity, v.team]).size).toBe(4);
    }
  });

  it("每个境界节点都有名称", () => {
    const n = [...config("realm/realm_nodes.yaml").matchAll(/node_id: (\d+)/gu)].length;
    for (let i = 1; i <= n; i += 1) expect(realmNodeName(i)).not.toMatch(/^loc\./u);
    expect(realmNodeName(1)).toBe("炼气初期");
  });
});

describe("名称即时提示（只是辅助）", () => {
  it("按字符数而不是 UTF-16 单元计长", () => {
    expect(nameLength("山海")).toBe(2);
    expect(nameLength("𠀀𠀁")).toBe(2);
  });
  it("过短、过长提示长度；范围内与空输入不提示", () => {
    expect(advisoryNameIssue("甲")).toBe("length");
    expect(advisoryNameIssue("一二三四五六七八九")).toBe("length");
    expect(advisoryNameIssue("甲乙")).toBeNull();
    expect(advisoryNameIssue("")).toBeNull();
  });
});
