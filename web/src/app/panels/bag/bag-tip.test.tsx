// @vitest-environment jsdom
// 背包物品提示（用户试玩：月痕青锋悬停、选中都看不到属性）：悬停出提示、单击在详情区显示同样内容、未穿戴装备带同部位对比。
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { Binding, ContainerKind, ItemLocation, StackCategory } from "../../../gen/shj/v1/asset_types_pb";
import { t } from "../../../i18n";
import { tb } from "../../../i18n/bag";
import { ti } from "../../../i18n/item-tip";
import { container, instance, stack, sync } from "../../../state/asset/testing/fixtures";
import { applyAssetViewSync, EMPTY_ASSETS } from "../../../state/asset/view";
import { bagViewFromAssets, type BagCatalog } from "./bag-assets";
import { BagWindow } from "./BagWindow";

afterEach(cleanup);

const NAMES: Record<string, string> = { "loc.item.eq_lq_wpn_qm.name": "月痕青锋", "loc.item.eq_old.name": "旧剑", "cfg.item.mat_herb": "青石砂" };
const CATALOG: BagCatalog = { name: (k) => NAMES[k] ?? k };

const SWORD = instance("eq-1", {
  templateId: "eq_lq_wpn_qm",
  nameKey: "loc.item.eq_lq_wpn_qm.name",
  slotId: "weapon",
  qualityId: "ling",
  binding: Binding.CHARACTER,
  displayStats: [{ statId: "ATK_MIN", value: 24n }, { statId: "ATK_MAX", value: 30n }], baseStats: [{ statId: "ATK_MIN", value: 24n }, { statId: "ATK_MAX", value: 30n }],
  affixes: [{ affixId: "aff_crit", tier: 2, value: 120n }],
});

function bag(withWorn: boolean) {
  const worn = instance("eq-0", { templateId: "eq_old", nameKey: "loc.item.eq_old.name", slotId: "weapon", location: ItemLocation.EQUIPPED, displayStats: [{ statId: "ATK_MIN", value: 20n }, { statId: "ATK_MAX", value: 30n }], baseStats: [{ statId: "ATK_MIN", value: 20n }, { statId: "ATK_MAX", value: 30n }] });
  const assets = applyAssetViewSync(
    EMPTY_ASSETS,
    sync({
      full: true,
      containers: [container(ContainerKind.BAG, "bag", 12, ["eq-1", "st-1"]), ...(withWorn ? [container(ContainerKind.EQUIPPED, "equip", 8, ["eq-0"], 1n, ["weapon"])] : [])],
      items: [SWORD, ...(withWorn ? [worn] : [])],
      stacks: [stack("st-1", 7n, { templateId: "mat_herb", category: StackCategory.MATERIAL, qualityId: "fan" })],
    }),
  );
  return bagViewFromAssets(assets, CATALOG, () => false);
}

const open = (withWorn = false) => render(<BagWindow phase="ready" bag={bag(withWorn)} inline initial={{ x: 0, y: 0 }} onClose={vi.fn()} onGoWarehouse={vi.fn()} onGoSell={vi.fn()} />);
const cell = (name: string): HTMLElement => within(screen.getByTestId("bag-grid")).getByRole("button", { name: new RegExp(name, "u") });

describe("背包悬停提示", () => {
  it("悬停装备显示基础属性与词条", () => {
    open();
    fireEvent.pointerEnter(cell("月痕青锋"), { clientX: 10, clientY: 10 });
    const tip = screen.getByRole("tooltip");
    expect(tip.textContent).toContain("月痕青锋");
    expect(tip.textContent).toContain(ti("loc.ui.item_tip.stat.atk_min"));
    expect(tip.textContent).toContain("24");
    expect(tip.textContent).toContain(ti("loc.ui.item_tip.affix.aff_crit"));
    expect(tip.textContent).toContain(t("loc.ui.item_tip.bound"));
  });

  it("悬停材料显示品类与数量", () => {
    open();
    fireEvent.pointerEnter(cell("青石砂"), { clientX: 10, clientY: 10 });
    const tip = screen.getByRole("tooltip");
    expect(tip.textContent).toContain(ti("loc.ui.item_tip.category.material"));
    expect(tip.textContent).toContain("7");
  });

  it("同部位穿着装备时悬停提示带对比（差值 = 两件 display_stats 相减）", () => {
    open(true);
    fireEvent.pointerEnter(cell("月痕青锋"), { clientX: 10, clientY: 10 });
    const compare = within(screen.getByRole("tooltip")).getByRole("region", { name: t("loc.ui.compare.title") });
    expect(compare.textContent).toContain(ti("loc.ui.item_tip.stat.atk_min"));
    expect(compare.textContent).toContain("+4");
  });
});

describe("背包选中详情", () => {
  it("没选时提示去选；单击一件后详情区显示同样的属性与对比", () => {
    open(true);
    const detail = screen.getByTestId("bag-detail");
    expect(detail.textContent).toContain(tb("loc.ui.bag.detail_hint"));
    fireEvent.click(cell("月痕青锋"));
    expect(detail.textContent).toContain(ti("loc.ui.item_tip.stat.atk_min"));
    expect(detail.textContent).toContain("24");
    expect(within(detail).getByRole("region", { name: t("loc.ui.compare.title") }).textContent).toContain("+4");
  });
});
