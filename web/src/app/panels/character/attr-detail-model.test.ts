import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { AttributeDetailViewSchema, AttributeSourceGroup } from "../../../gen/shj/v1/world_combat_pb";
import type { AttrRow } from "./character-model";
import { withAttrDetail } from "./attr-detail-model";

const ROWS: readonly AttrRow[] = [
  { id: "hp_max", effective: 610, cap: null, overflow: 0, unit: "flat" },
  { id: "attack", effective: 40, max: 60, cap: null, overflow: 0, unit: "flat" },
  { id: "crit_rate", effective: 500, cap: null, overflow: 0, unit: "bps" },
];
const names = (id: string): string | null => (id === "eq-1" ? "月痕青锋" : null);
const detail = create(AttributeDetailViewSchema, {
  panelVersion: 2n,
  attributes: [
    { statId: "HP_MAX", value: 610n, permanentCap: 600n, combatCap: 700n, overflow: 10n, sources: [
      { group: AttributeSourceGroup.BASE, sourceId: "node_3", rawValue: 520n, effectiveValue: 520n },
      { group: AttributeSourceGroup.EQUIPMENT, sourceId: "eq-1", rawValue: 100n, effectiveValue: 90n, overflow: 10n, capVersion: "v2" },
    ] },
    { statId: "ATK_MIN", value: 40n, sources: [{ group: AttributeSourceGroup.EQUIPMENT, sourceId: "eq-1", rawValue: 40n, effectiveValue: 40n }] },
    { statId: "ATK_MAX", value: 60n, sources: [{ group: AttributeSourceGroup.EQUIPMENT, sourceId: "eq-1", rawValue: 60n, effectiveValue: 60n }] },
    { statId: "CRIT_CHANCE", value: 500n, sources: [{ group: 99 as AttributeSourceGroup, sourceId: "gm", rawValue: 500n, effectiveValue: 500n }] },
  ],
});

describe("属性明细并进面板行（UI-CHAR-002）：上限、溢出、来源都用服务端给的，不自己算", () => {
  it("上限取永久上限、战斗上限另给；溢出取服务端值", () => {
    const hp = withAttrDetail(ROWS, detail, names)[0];
    expect(hp).toMatchObject({ cap: 600, combatCap: 700, overflow: 10 });
  });
  it("来源按服务端顺序列出：分组、装备显示物品名、生效值、溢出与口径版本", () => {
    expect(withAttrDetail(ROWS, detail, names)[0]?.sources).toEqual([
      { group: "base", name: null, effective: 520, overflow: 0, capVersion: "" },
      { group: "equipment", name: "月痕青锋", effective: 90, overflow: 10, capVersion: "v2" },
    ]);
  });
  it("攻击区间：下端与上端来源按同一来源配对，给出 max", () => {
    expect(withAttrDetail(ROWS, detail, names)[1]?.sources).toEqual([{ group: "equipment", name: "月痕青锋", effective: 40, max: 60, overflow: 0, capVersion: "" }]);
  });
  it("不认识的分组按“其他”", () => {
    expect(withAttrDetail(ROWS, detail, names)[2]?.sources?.[0]?.group).toBe("other");
  });
  it("“其他”里的规则行认出是哪条规则（攻击区间派生、保底补足、GM 调整），不认识的不标", () => {
    const other = (sourceId: string) => create(AttributeDetailViewSchema, { attributes: [{ statId: "CRIT_CHANCE", sources: [{ group: AttributeSourceGroup.OTHER, sourceId, effectiveValue: -6n }] }] });
    expect(withAttrDetail(ROWS, other("rule:attack_spread"), names)[2]?.sources?.[0]?.rule).toBe("attack_spread");
    expect(withAttrDetail(ROWS, other("rule:stat_floor"), names)[2]?.sources?.[0]?.rule).toBe("stat_floor");
    expect(withAttrDetail(ROWS, other("gm"), names)[2]?.sources?.[0]?.rule).toBe("gm");
    expect(withAttrDetail(ROWS, other("rule:new_thing"), names)[2]?.sources?.[0]?.rule).toBeUndefined();
  });
  // ISS-323 方案 C：上限截断单列一行 rule:stat_cap（分组其他，生效 −N、溢出 N），各来源行显示原始贡献，加起来等于有效值。
  it("上限截断行认作 stat_cap；攻击只有上端被截断时也列出这一行（下端记 0）", () => {
    const capped = create(AttributeDetailViewSchema, {
      attributes: [
        { statId: "HP_MAX", value: 180n, sources: [
          { group: AttributeSourceGroup.BASE, sourceId: "node_3", rawValue: 100n, effectiveValue: 100n },
          { group: AttributeSourceGroup.OTHER, sourceId: "rule:stat_cap", rawValue: 0n, effectiveValue: -4n, overflow: 4n },
        ] },
        { statId: "ATK_MIN", value: 40n, sources: [{ group: AttributeSourceGroup.EQUIPMENT, sourceId: "eq-1", rawValue: 40n, effectiveValue: 40n }] },
        { statId: "ATK_MAX", value: 56n, sources: [
          { group: AttributeSourceGroup.EQUIPMENT, sourceId: "eq-1", rawValue: 60n, effectiveValue: 60n },
          { group: AttributeSourceGroup.OTHER, sourceId: "rule:stat_cap", rawValue: 0n, effectiveValue: -4n, overflow: 4n },
        ] },
      ],
    });
    const rows = withAttrDetail(ROWS, capped, names);
    expect(rows[0]?.sources?.[1]).toMatchObject({ group: "other", rule: "stat_cap", effective: -4, overflow: 4 });
    expect(rows[1]?.sources).toEqual([
      { group: "equipment", name: "月痕青锋", effective: 40, max: 60, overflow: 0, capVersion: "" },
      { group: "other", name: null, rule: "stat_cap", effective: 0, max: -4, overflow: 4, capVersion: "" },
    ]);
  });
  it("没有明细时行原样返回（不显示来源）", () => {
    expect(withAttrDetail(ROWS, null, names)).toBe(ROWS);
  });
});
