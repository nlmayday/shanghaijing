// 物品提示数据由资产视图映射（P2-C02 接线）：装备属性、词条取 display_stats / affixes；对比只做两份 display_stats 逐项相减；
// 堆叠只显示视图里现有的字段，后端还没下发的（堆叠上限、售价、说明、效果、冷却时长）一律不给。
import { describe, expect, it } from "vitest";
import { Binding, SourceClass, StackCategory } from "../../gen/shj/v1/asset_types_pb";
import { t } from "../../i18n";
import { instance, stack } from "../../state/asset/testing/fixtures";
import { compareRows, instanceTipOf, sellOf, stackTipOf, useEffectOf } from "./item-tip";
import { ti } from "../../i18n/item-tip";

describe("装备对比：两件的服务端 display_stats 逐项相减", () => {
  it("同一属性相减；只有一边有的属性按另一边为 0；比例类属性按万分点", () => {
    const rows = compareRows(
      [{ statId: "ATK_MIN", value: 30n }, { statId: "CRIT_CHANCE", value: 250n }],
      [{ statId: "ATK_MIN", value: 24n }, { statId: "DEF", value: 10n }],
    );
    expect(rows).toEqual([
      { label: ti("loc.ui.item_tip.stat.atk_min"), delta: 6, unit: "flat" },
      { label: ti("loc.ui.item_tip.stat.crit_chance"), delta: 250, unit: "bps" },
      { label: ti("loc.ui.item_tip.stat.def"), delta: -10, unit: "flat" },
    ]);
  });

  it("两件都没有属性时没有差值行", () => {
    expect(compareRows([], [])).toEqual([]);
  });
});

describe("装备提示", () => {
  const sword = instance("eq-1", {
    templateId: "eq_lq_wpn_qm",
    slotId: "weapon",
    qualityId: "ling",
    aptitudeBandId: "rare",
    binding: Binding.CHARACTER,
    sourceClass: SourceClass.NATURAL,
    node: 2,
    displayStats: [{ statId: "ATK_MIN", value: 24n }, { statId: "CRIT_CHANCE", value: 150n }],
    affixes: [{ affixId: "aff_crit", tier: 2, value: 120n }],
  });

  it("基础属性、词条与档位、资质档、来源、境界、绑定都来自视图，标签走文案表", () => {
    const tip = instanceTipOf(sword, "月痕青锋", null);
    expect(tip.kind).toBe("equipment");
    if (tip.kind !== "equipment") return;
    expect(tip.detail).toMatchObject({ name: "月痕青锋", quality: "ling", bound: true, aptitudeText: ti("loc.ui.item_tip.aptitude.rare"), sourceText: ti("loc.ui.item_tip.source.natural") });
    expect(tip.detail.baseStats).toEqual([
      { label: ti("loc.ui.item_tip.stat.atk_min"), value: "+24" },
      { label: ti("loc.ui.item_tip.stat.crit_chance"), value: "+1.5%" },
    ]);
    expect(tip.detail.affixes).toEqual([{ label: ti("loc.ui.item_tip.affix.aff_crit"), tierText: ti("loc.ui.item_tip.tier", { tier: 2 }) }]);
    expect(tip.detail.realmText).toBeDefined();
    expect(tip.compare).toBeUndefined();
  });

  it("同部位有已穿戴的装备时带对比行", () => {
    const worn = instance("eq-0", { slotId: "weapon", displayStats: [{ statId: "ATK_MIN", value: 20n }] });
    const tip = instanceTipOf(sword, "月痕青锋", worn);
    expect(tip.kind === "equipment" ? tip.compare : null).toEqual(compareRows(sword.displayStats, worn.displayStats));
  });

  it("文案表里没有的属性与词条照写服务端 ID，不丢行", () => {
    const tip = instanceTipOf(instance("eq-2", { displayStats: [{ statId: "NEW_STAT", value: 1n }], affixes: [{ affixId: "aff_new", tier: 1, value: 1n }] }), "x", null);
    if (tip.kind !== "equipment") throw new Error("kind");
    expect(tip.detail.baseStats[0]?.label).toBe("NEW_STAT");
    expect(tip.detail.affixes[0]?.label).toBe("aff_new");
  });
});

describe("堆叠提示", () => {
  it("名称、品阶、品类、数量、绑定、冷却组；没有堆叠上限与售价等可选项", () => {
    const tip = stackTipOf(stack("st-1", 12n, { qualityId: "fan", category: StackCategory.CONSUMABLE, cooldownGroup: "CONSUMABLE", binding: Binding.CHARACTER }), "一阶归血散");
    expect(tip.kind).toBe("stack");
    if (tip.kind !== "stack") return;
    expect(tip.detail).toEqual({
      name: "一阶归血散",
      quality: "fan",
      categoryText: ti("loc.ui.item_tip.category.consumable"),
      amount: 12,
      bound: true,
      cooldownGroupText: ti("loc.ui.item_tip.cooldown_group.consumable"),
    });
  });

  it("任务物品写任务物品；没有品阶为 null；没有冷却组不写；未绑定", () => {
    const tip = stackTipOf(stack("st-2", 1n, { category: StackCategory.QUEST_ITEM, binding: Binding.UNBOUND }), "信物");
    if (tip.kind !== "stack") throw new Error("kind");
    expect(tip.detail.categoryText).toBe(ti("loc.ui.item_tip.category.quest_item"));
    expect(tip.detail.quality).toBeNull();
    expect(tip.detail.cooldownGroupText).toBeUndefined();
    expect(tip.detail.bound).toBe(false);
    expect(t("loc.ui.item_tip.bound")).not.toBe("");
  });
});

describe("后端将补的堆叠字段（StackView 19–24）的映射：只换单位，不算数", () => {
  it("药品效果：资源名走文案表，间隔、持续、每跳万分比原样带过去；没有效果为 undefined", () => {
    expect(useEffectOf({ effectId: "e", summaryKey: "", resourceId: "hp", amountBpsPerTick: 300, durationMs: 5000n, tickMs: 1000n })).toEqual({ resourceText: ti("loc.ui.item_tip.resource.hp"), amountBpsPerTick: 300, durationMs: 5000, tickMs: 1000 });
    expect(useEffectOf({ effectId: "e", summaryKey: "", resourceId: "mp", amountBpsPerTick: 400, durationMs: 0n, tickMs: 0n })).toEqual({ resourceText: ti("loc.ui.item_tip.resource.mp"), amountBpsPerTick: 400 });
    expect(useEffectOf(undefined)).toBeUndefined();
  });

  it("出售：可出售带单价；不可出售为 not_sellable", () => {
    expect(sellOf(true, 12n)).toEqual({ kind: "price", amount: 12n });
    expect(sellOf(false, 0n)).toEqual({ kind: "not_sellable" });
  });
});
