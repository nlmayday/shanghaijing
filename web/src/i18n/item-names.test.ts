// 物品名：配置表 item_templates.yaml 里每个 display_name_key 在客户端文案表里都有（物品名表 zh-CN-items.ts，随世界分包；背包拿不到名字就显示“未鉴定物品”）。
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { hasItemCopy as hasCopy, itemCopy as lookupCopy } from "./items";

const yaml = readFileSync(fileURLToPath(new URL("../../../data/config/item/item_templates.yaml", import.meta.url)), "utf8");
const keys = [...yaml.matchAll(/display_name_key:\s*(\S+)/gu)].map((m) => m[1] as string);

describe("物品名文案", () => {
  it("配置里有物品模板", () => {
    expect(keys.length).toBeGreaterThan(10);
  });

  it("每个物品模板的名字键都有文案", () => {
    expect(keys.filter((k) => !hasCopy(k))).toEqual([]);
  });

  it("每个装备模板的名字键都有文案（55 件，名称依据 02_requirements/21§2）", () => {
    const eq = readFileSync(fileURLToPath(new URL("../../../data/config/item/equipment_templates.yaml", import.meta.url)), "utf8");
    const eqKeys = [...eq.matchAll(/display_name_key:\s*(\S+)/gu)].map((m) => m[1] as string);
    expect(eqKeys).toHaveLength(55);
    expect(eqKeys.filter((k) => !hasCopy(k))).toEqual([]);
    expect(lookupCopy("loc.item.eq_lq_wpn_qm.name")).toBe("月痕青锋");
  });

  it("每个物品模板都有用途说明（StackView.description_key = loc.item.<template_id>.desc）", () => {
    const ids = [...yaml.matchAll(/^\s+template_id:\s*(\S+)/gmu)].map((m) => m[1] as string);
    expect(ids.length).toBe(keys.length);
    expect(ids.map((id) => `loc.item.${id}.desc`).filter((k) => !hasCopy(k))).toEqual([]);
  });

  it("每个使用效果都有摘要文案（UseEffectSummary.summary_key = loc.item.effect.<effect_id>.summary）", () => {
    const effects = [...new Set([...yaml.matchAll(/use_effect_id:\s*(\S+)/gu)].map((m) => m[1] as string))];
    expect(effects.length).toBeGreaterThan(0);
    expect(effects.map((id) => `loc.item.effect.${id}.summary`).filter((k) => !hasCopy(k))).toEqual([]);
  });

  it("分阶药品名带阶数（总指挥 2026-12-08：写成“一阶……”）", () => {
    expect(lookupCopy("loc.item.item_hp_potion_t1.name")).toBe("一阶归血散");
    expect(lookupCopy("loc.item.item_mp_potion_t5.name")).toBe("五阶回灵散");
  });
});
