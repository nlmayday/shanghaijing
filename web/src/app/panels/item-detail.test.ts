import { describe, expect, it } from "vitest";
import { Binding } from "../../gen/shj/v1/asset_types_pb";
import { instance } from "../../state/asset/testing/fixtures";
import { itemDetailOf, type ItemDetailCatalog } from "./item-detail";

const CATALOG: ItemDetailCatalog = {
  name: (k) => `名:${k}`,
  statLabel: (id) => `属性:${id}`,
  affixLabel: (id) => `词条:${id}`,
  tierText: (tier) => `${tier}档`,
  aptitudeText: (band) => `资质:${band}`,
  sourceText: (i) => `来源:${i.sourceMonsterTemplateId}@${i.sourceMapId}`,
};

describe("物品提示视图由资产实例映射（数值全部取服务端）", () => {
  const inst = instance("eq-1", {
    qualityId: "bao",
    aptitudeBandId: "rare",
    binding: Binding.CHARACTER,
    sourceMonsterTemplateId: "m_fox",
    sourceMapId: "qingqiu",
    displayStats: [{ statId: "ATTACK", value: 120n }, { statId: "CRIT_RATE_bps", value: 250n }],
    affixes: [{ affixId: "aff_hp", tier: 2, value: 30n }],
    node: 3,
  });

  it("名称、品阶、资质档、基础属性、词条与档位、来源、绑定", () => {
    const v = itemDetailOf(inst, CATALOG);
    expect(v).toMatchObject({ name: "名:cfg.item.eq_sword", quality: "bao", aptitudeText: "资质:rare", sourceText: "来源:m_fox@qingqiu", bound: true });
    expect(v.baseStats).toEqual([
      { label: "属性:ATTACK", value: "+120" },
      { label: "属性:CRIT_RATE_bps", value: "+2.5%" },
    ]);
    expect(v.affixes).toEqual([{ label: "词条:aff_hp", tierText: "2档" }]);
  });

  it("没有资质档时不显示资质；境界要求取实例的境界节点", () => {
    const v = itemDetailOf(instance("eq-2", { node: 3 }), CATALOG);
    expect(v.aptitudeText).toBeUndefined();
    expect(v.realmText).toBeDefined();
  });

  it("未知品阶退回凡品；未绑定", () => {
    const v = itemDetailOf(instance("eq-3", { qualityId: "weird" }), CATALOG);
    expect(v.quality).toBe("fan");
    expect(v.bound).toBe(false);
  });
});
