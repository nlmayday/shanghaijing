// @vitest-environment jsdom
// 商店物品格悬停：商品、出售列表、回购列表都用同一个物品提示；数据来自服务端视图。
import { create } from "@bufbuild/protobuf";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { ShopSellPreviewSchema } from "../../../gen/shj/v1/asset_pb";
import { Binding, ContainerKind, StackCategory } from "../../../gen/shj/v1/asset_types_pb";
import { ShopAccess, ShopViewSchema } from "../../../gen/shj/v1/asset_views_pb";
import { ti } from "../../../i18n/item-tip";
import { container, instance, stack, sync, wallet } from "../../../state/asset/testing/fixtures";
import { applyAssetViewSync, EMPTY_ASSETS } from "../../../state/asset/view";
import type { BagCatalog } from "../bag/bag-assets";
import { shopBuybackViewFrom, shopBuyViewFrom, shopSellViewFrom } from "./shop-assets";
import { ShopSlot } from "./shop-parts";

afterEach(cleanup);

const CATALOG: BagCatalog = { name: (k) => `名:${k}` };

const view = create(ShopViewSchema, {
  shopId: "shop_1",
  access: ShopAccess.OK,
  offers: [{ offerId: "hp", offerVersion: 1, templateId: "hp", nameKey: "cfg.item.hp", qualityId: "fan", binding: Binding.CHARACTER, unitPrice: 10n, currencyId: "spirit_stone", maxQuantity: 5, available: true }],
  buyback: { entries: [{ buybackEntryId: "bb-1", itemId: "bst-1", price: 2n, currencyId: "spirit_stone" }], count: 1, limit: 30 },
  buybackStacks: [stack("bst-1", 4n, { nameKey: "cfg.item.herb", category: StackCategory.MATERIAL })],
});

const assets = applyAssetViewSync(
  EMPTY_ASSETS,
  sync({
    full: true,
    containers: [container(ContainerKind.BAG, "bag", 10, ["eq-1", "st-1"])],
    items: [instance("eq-1", { displayStats: [{ statId: "DEF", value: 9n }], baseStats: [{ statId: "DEF", value: 9n }] })],
    stacks: [stack("st-1", 3n, { category: StackCategory.CONSUMABLE })],
    wallets: [wallet("spirit_stone", 100n)],
  }),
);

describe("商店物品提示", () => {
  it("商品带堆叠提示：名称、绑定，没有占位数", () => {
    const offer = shopBuyViewFrom(view, assets, CATALOG, false)?.offers[0];
    expect(offer?.tip?.kind).toBe("stack");
  });

  it("出售列表：装备带属性，堆叠带品类", () => {
    const list = create(ShopSellPreviewSchema, { lines: [] });
    const items = shopSellViewFrom(view, assets, CATALOG, list, null)?.items ?? [];
    const eq = items.find((i) => i.instanceId === "eq-1")?.tip;
    expect(eq?.kind === "equipment" ? eq.detail.baseStats[0]?.label : null).toBe(ti("loc.ui.item_tip.stat.def"));
    const st = items.find((i) => i.instanceId === "st-1")?.tip;
    expect(st?.kind === "stack" ? st.detail.categoryText : null).toBe(ti("loc.ui.item_tip.category.consumable"));
  });

  it("回购列表的堆叠带提示", () => {
    expect(shopBuybackViewFrom(view, CATALOG).entries[0]?.tip?.kind).toBe("stack");
  });

  it("物品格悬停出提示", () => {
    const offer = shopBuyViewFrom(view, assets, CATALOG, false)?.offers[0];
    if (offer === undefined) throw new Error("offer");
    render(<ShopSlot item={offer} />);
    fireEvent.pointerEnter(screen.getByRole("button"), { clientX: 5, clientY: 5 });
    expect(screen.getByRole("tooltip").textContent).toContain("名:cfg.item.hp");
  });
});

describe("出售与回购列表的物品图标与背包一致（总指挥 2026-12-25：出售列表显示文字占位）", () => {
  const ICON = "ICN_ITEM_HPPOT_DEFAULT_ICON_V001";
  const withIcons = applyAssetViewSync(
    EMPTY_ASSETS,
    sync({
      full: true,
      containers: [container(ContainerKind.BAG, "bag", 10, ["eq-1", "st-1"])],
      items: [instance("eq-1", { iconAssetId: ICON })],
      stacks: [stack("st-1", 3n, { category: StackCategory.CONSUMABLE, iconAssetId: ICON })],
    }),
  );
  it("出售列表：装备和堆叠都带模板图标", () => {
    const items = shopSellViewFrom(view, withIcons, CATALOG, create(ShopSellPreviewSchema, { lines: [] }), null)?.items ?? [];
    expect(items.map((i) => i.iconId)).toEqual([ICON, ICON]);
  });
  it("回购列表：带模板图标", () => {
    const v = create(ShopViewSchema, { ...view, buybackStacks: [stack("bst-1", 4n, { iconAssetId: ICON })] });
    expect(shopBuybackViewFrom(v, CATALOG).entries[0]?.iconId).toBe(ICON);
  });
});
