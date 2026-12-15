// 快捷栏格子带上背包里第一堆的物品提示（世界侧取数，HUD 只显示）。
import { describe, expect, it } from "vitest";
import type { BagItem } from "../app/panels/bag/bag-model";
import { emptyLayout, withItemAt } from "../app/panels/hud/hotbar-layout";
import type { ItemTip } from "../ui/ItemHoverTip";
import { hotbarCells } from "./hud-hotbar";

const TIP: ItemTip = { kind: "stack", detail: { name: "归血散", quality: "fan", amount: 3, bound: false } };
const pill: BagItem = { instanceId: "a", name: "归血散", quality: "fan", category: "consumable", templateId: "pill", count: 3, bound: false, locked: false, tip: TIP };

describe("快捷栏格子的物品提示", () => {
  it("取背包里该模板第一堆的提示；背包里没有时不带", () => {
    const layout = withItemAt(emptyLayout(), "4", "pill");
    expect(hotbarCells(layout, [pill], new Map(), (id) => id).get("4")?.tip).toBe(TIP);
    expect(hotbarCells(layout, [], new Map(), (id) => id).get("4")?.tip).toBeUndefined();
  });
});
