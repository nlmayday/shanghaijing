// 物品提示数据由资产视图映射（P2-C02 接线）：装备属性、词条取 display_stats / affixes；对比只做两份 display_stats 逐项相减；
// 堆叠只显示视图里现有的字段，后端还没下发的（堆叠上限、售价、说明、效果、冷却时长）一律不给。
import { describe, expect, it } from "vitest";
import { Binding, SourceClass, StackCategory } from "../../gen/shj/v1/asset_types_pb";
import { t } from "../../i18n";
import { instance, stack } from "../../state/asset/testing/fixtures";
import { instanceTipOf, sellOf, stackTipOf, effectSummaryOf } from "./item-tip";
import { ti } from "../../i18n/item-tip";
import { itemCopy } from "../../i18n/items";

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
    baseStats: [{ statId: "ATK_MIN", value: 24n }, { statId: "CRIT_CHANCE", value: 30n }],
    affixes: [{ affixId: "aff_crit", tier: 2, value: 120n, statId: "CRIT_CHANCE" }],
  });

  it("基础属性、词条与档位、资质档、来源、境界、绑定都来自视图，标签走文案表", () => {
    const tip = instanceTipOf(sword, "月痕青锋");
    expect(tip.kind).toBe("equipment");
    if (tip.kind !== "equipment") return;
    expect(tip.detail).toMatchObject({ name: "月痕青锋", quality: "ling", bound: true, aptitudeText: ti("loc.ui.item_tip.aptitude.rare"), sourceText: ti("loc.ui.item_tip.source.natural") });
    expect(tip.detail.baseStats).toEqual([
      { label: ti("loc.ui.item_tip.stat.atk_min"), value: "+24" },
      { label: ti("loc.ui.item_tip.stat.crit_chance"), value: "+0.3%" },
    ]);
    expect(tip.detail.affixes).toEqual([{ label: ti("loc.ui.item_tip.stat.crit_chance"), value: "+1.2%", tierText: "二档" }]);
    expect(tip.detail.realmText).toBeDefined();
    expect(tip.compare).toBeUndefined();
  });

  it("套装名、唯一名按配置的显示名键查表（02_requirements/21 §5 §7）；表里没有的 ID 不显示", () => {
    const tip = instanceTipOf(instance("eq-9", { slotId: "weapon", setId: "set_qm", uniqueId: "uni_sword_void" }), "剑");
    if (tip.kind !== "equipment") throw new Error("kind");
    expect(tip.detail).toMatchObject({ slotText: "武器", setText: "青冥剑宗", uniqueText: "太虚剑" });
    const unknown = instanceTipOf(instance("eq-10", { setId: "set_nope", uniqueId: "uni_nope" }), "剑");
    if (unknown.kind !== "equipment") throw new Error("kind");
    expect(unknown.detail.setText).toBeUndefined();
    expect(unknown.detail.uniqueText).toBeUndefined();
  });

  // P2-C04（总指挥 2026-12-26，AGENTS §4 客户端不算数值）：对比只取服务端对比回复，提示本身不带客户端相减的对比行。
  it("装备提示不带对比行（对比取服务端回复，见 bag-compare）", () => {
    const tip = instanceTipOf(sword, "月痕青锋");
    expect(tip.kind === "equipment" ? tip.compare : "x").toBeUndefined();
  });

  it("适用门派：allowed_class_ids 按门派名文案列出；空列表写通用", () => {
    const only = instanceTipOf(instance("eq-3", { allowedClassIds: ["qmj", "zyw"] }), "x");
    const any = instanceTipOf(instance("eq-4", { allowedClassIds: [] }), "x");
    if (only.kind !== "equipment" || any.kind !== "equipment") throw new Error("kind");
    expect(only.detail.classText).toBe([t("loc.class.qmj.name"), t("loc.class.zyw.name")].join(ti("loc.ui.item_tip.class_sep")));
    expect(any.detail.classText).toBe(ti("loc.ui.item_tip.class_any"));
  });

  it("文案表里没有的属性与词条照写服务端 ID，不丢行", () => {
    const tip = instanceTipOf(instance("eq-2", { baseStats: [{ statId: "NEW_STAT", value: 1n }], affixes: [{ affixId: "aff_new", tier: 1, value: 1n }] }), "x");
    if (tip.kind !== "equipment") throw new Error("kind");
    expect(tip.detail.baseStats[0]?.label).toBe("NEW_STAT");
    expect(tip.detail.affixes[0]?.label).toBe("aff_new");
  });
});

describe("堆叠提示", () => {
  it("名称、品阶、品类、数量、绑定、冷却组；没有堆叠上限、说明、效果、冷却时不写，不能卖写不可出售", () => {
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
      sell: { kind: "not_sellable" },
    });
  });

  it("StackView 19–24：堆叠上限、售价、用途说明、使用效果、冷却时长都照服务端值带过去", () => {
    const s = stack("st-3", 3n, {
      category: StackCategory.CONSUMABLE,
      stackMax: 99n,
      sellable: true,
      sellPrice: 6n,
      descriptionKey: "loc.ui.item_tip.class",
      useEffect: { effectId: "eff_hp", summaryKey: "", resourceId: "hp", amountFlat: 0n, amountBpsPerTick: 300, durationMs: 5000n, tickMs: 1000n },
      cooldownMs: 10000n,
    });
    const tip = stackTipOf(s, "一阶归血散");
    if (tip.kind !== "stack") throw new Error("kind");
    expect(tip.detail).toMatchObject({
      stackMax: 99,
      sell: { kind: "price", amount: 6n },
      descriptionText: t("loc.ui.item_tip.class"),
      useEffect: { resourceText: ti("loc.ui.item_tip.resource.hp"), amountBpsPerTick: 300, durationMs: 5000, tickMs: 1000 },
      cooldownMs: 10000,
    });
  });

  it("用途说明取物品文案表（zh-CN-items 的 loc.item.<模板>.desc）", () => {
    const tip = stackTipOf(stack("st-5", 1n, { descriptionKey: "loc.item.item_hp_potion_t1.desc" }), "x");
    if (tip.kind !== "stack") throw new Error("kind");
    expect(tip.detail.descriptionText).toBe(itemCopy("loc.item.item_hp_potion_t1.desc"));
    expect(tip.detail.descriptionText).not.toBe("");
  });

  it("文案表里没有的说明键不写说明行（不把键名当正文）", () => {
    const tip = stackTipOf(stack("st-4", 1n, { descriptionKey: "loc.item.no_such.desc" }), "x");
    if (tip.kind !== "stack") throw new Error("kind");
    expect(tip.detail.descriptionText).toBeUndefined();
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

describe("堆叠字段（StackView 19–24）的映射：只换单位，不算数", () => {
  it("药品效果：资源名走文案表，间隔、持续、每跳万分比原样带过去；没有效果为 undefined", () => {
    expect(effectSummaryOf({ effectId: "e", summaryKey: "", resourceId: "hp", amountFlat: 0n, amountBpsPerTick: 300, durationMs: 5000n, tickMs: 1000n })).toEqual({ resourceText: ti("loc.ui.item_tip.resource.hp"), amountBpsPerTick: 300, durationMs: 5000, tickMs: 1000 });
    expect(effectSummaryOf({ effectId: "e", summaryKey: "", resourceId: "mp", amountFlat: 0n, amountBpsPerTick: 400, durationMs: 0n, tickMs: 0n })).toEqual({ resourceText: ti("loc.ui.item_tip.resource.mp"), amountBpsPerTick: 400 });
    expect(effectSummaryOf(undefined)).toBeUndefined();
  });

  it("固定回复量（amount_flat）原样带过去，0 不给", () => {
    expect(effectSummaryOf({ effectId: "e", summaryKey: "", resourceId: "hp", amountFlat: 120n, amountBpsPerTick: 0, durationMs: 0n, tickMs: 0n })).toEqual({ resourceText: ti("loc.ui.item_tip.resource.hp"), amountFlat: 120 });
  });

  it("出售：可出售带单价；不可出售为 not_sellable", () => {
    expect(sellOf(true, 12n)).toEqual({ kind: "price", amount: 12n });
    expect(sellOf(false, 0n)).toEqual({ kind: "not_sellable" });
  });
});
