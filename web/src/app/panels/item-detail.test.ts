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
    displayStats: [{ statId: "ATTACK", value: 120n }, { statId: "CRIT_RATE_bps", value: 250n }, { statId: "HP_MAX", value: 30n }],
    baseStats: [{ statId: "ATTACK", value: 120n }, { statId: "CRIT_RATE_bps", value: 250n }],
    affixes: [{ affixId: "aff_hp", tier: 2, value: 30n, statId: "HP_MAX" }],
    node: 3,
  });

  it("名称、品阶、资质档、基础属性（只取底材 base_stats）、词条逐条（属性、数值、档位）、来源、绑定（总指挥 2026-12-16：同一属性不在两处重复）", () => {
    const v = itemDetailOf(inst, CATALOG);
    expect(v).toMatchObject({ name: "名:cfg.item.eq_sword", quality: "bao", aptitudeText: "资质:rare", sourceText: "来源:m_fox@qingqiu", bound: true });
    expect(v.baseStats).toEqual([
      { label: "属性:ATTACK", value: "+120" },
      { label: "属性:CRIT_RATE_bps", value: "+2.5%" },
    ]);
    expect(v.affixes).toEqual([{ label: "属性:HP_MAX", value: "+30", tierText: "2档" }]);
  });

  it("读不懂的词条（stat_id 为空）按词条名写、不写数值", () => {
    const v = itemDetailOf(instance("eq-3", { affixes: [{ affixId: "aff_new", tier: 1, value: 5n, statId: "" }] }), CATALOG);
    expect(v.affixes).toEqual([{ label: "词条:aff_new", tierText: "1档" }]);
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

describe("装备详情补全（UI-EQP-002）：部位、强化、锁定、测试标记，全取服务端实例", () => {
  const names = { ...CATALOG, slotText: (s: string) => (s === "weapon" ? "部位:weapon" : null) };
  it("有值才给：强化等级、部位名、锁定、测试标记", () => {
    const v = itemDetailOf(instance("eq-5", { slotId: "weapon", enhanceLevel: 3, locked: true, testMarked: true }), names);
    expect(v).toMatchObject({ slotText: "部位:weapon", enhanceLevel: 3, locked: true, testMarked: true });
  });
  it("没有强化、未锁定、非测试：这些字段都不给", () => {
    const v = itemDetailOf(instance("eq-6", { slotId: "" }), names);
    expect(v.enhanceLevel).toBeUndefined();
    expect(v.slotText).toBeUndefined();
    expect(v.locked).toBe(false);
    expect(v.testMarked).toBe(false);
  });
  it("套装与唯一：有 ID 且查得到名字才给", () => {
    const named = { ...names, setText: (id: string) => (id === "set_qm" ? "青冥" : null), uniqueText: (id: string) => (id === "uni_a" ? "剑魄" : null) };
    expect(itemDetailOf(instance("eq-8", { setId: "set_qm", uniqueId: "uni_a" }), named)).toMatchObject({ setText: "青冥", uniqueText: "剑魄" });
    const v = itemDetailOf(instance("eq-8", { setId: "set_x", uniqueId: "" }), named);
    expect(v.setText).toBeUndefined();
    expect(v.uniqueText).toBeUndefined();
  });

  it("部位名查不到（文案表没有）：不显示这一行，不写原始 ID", () => {
    expect(itemDetailOf(instance("eq-7", { slotId: "unknown_slot" }), names).slotText).toBeUndefined();
  });
});
