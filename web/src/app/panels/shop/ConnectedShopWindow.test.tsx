// @vitest-environment jsdom
import { create } from "@bufbuild/protobuf";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AssetResult, SellBlockReason, ShopSellPreviewSchema, type AssetCommand } from "../../../gen/shj/v1/asset_pb";
import { AssetOperation, Binding, ContainerKind, ItemLocation } from "../../../gen/shj/v1/asset_types_pb";
import { QuantityCapReason, ShopAccess, ShopViewSchema, type ShopView } from "../../../gen/shj/v1/asset_views_pb";
import { ErrorCode } from "../../../gen/shj/v1/errors_pb";
import { lookupCopy } from "../../../i18n";
import { errorCopyKey } from "../../../i18n/errors";
import { tsp } from "../../../i18n/shop";
import { sequentialRequestIds } from "../../../net/request-id";
import { createFakeClock } from "../../../net/testing/fake-clock";
import { createAssetSession, type AssetSession } from "../../../state/asset";
import { createShopStore, type ShopStore } from "../../../state/asset/shop";
import { createFakeAssetNet, type FakeAssetNet } from "../../../state/asset/testing/fake-net";
import { container, instance, result, resultPayload, stack, sync, syncPayload, wallet } from "../../../state/asset/testing/fixtures";
import type { BagCatalog } from "../bag/bag-assets";
import { ConnectedShopWindow } from "./ConnectedShopWindow";
import { applyAssetViewSync, EMPTY_ASSETS } from "../../../state/asset/view";
import { shopBuyViewFrom } from "./shop-assets";

afterEach(cleanup);

const NOW = Date.UTC(2026, 11, 2, 12, 0);
const MIN = 60_000;
const CATALOG: BagCatalog = { name: (k) => `名:${k}` };
const NPC = 77n;

const offerInit = (over: Record<string, unknown> = {}) => ({
  offerId: "hp",
  offerVersion: 1,
  templateId: "hp",
  nameKey: "cfg.item.hp",
  qualityId: "fan",
  binding: Binding.CHARACTER,
  unitPrice: 10n,
  currencyId: "spirit_stone",
  stackable: true,
  maxStack: 99,
  purchaseLimit: 30,
  purchased: 3,
  resetAtUnixMs: BigInt(NOW + 3 * 60 * MIN),
  maxQuantity: 27,
  maxQuantityReason: QuantityCapReason.LIMIT_REMAINING,
  available: true,
  ...over,
});

const shopView = (over: Record<string, unknown> = {}): ShopView =>
  create(ShopViewSchema, {
    shopId: "shop_1",
    npcEntityId: NPC,
    access: ShopAccess.OK,
    offers: [offerInit(), offerInit({ offerId: "ref", nameKey: "cfg.item.ref", unitPrice: 25n, purchaseLimit: 5, purchased: 5, maxQuantity: 0, maxQuantityReason: QuantityCapReason.LIMIT_REMAINING, available: false, unavailableErrorCode: ErrorCode.SHOP_LIMIT_REACHED })],
    buyback: { entries: [{ buybackEntryId: "bb-1", itemId: "bst-1", price: 2n, currencyId: "spirit_stone", soldAtUnixMs: BigInt(NOW - 60 * MIN), expiresAtUnixMs: BigInt(NOW + 23 * 60 * MIN) }], count: 3, limit: 30 },
    buybackStacks: [stack("bst-1", 4n, { nameKey: "cfg.item.herb_sold", qualityId: "ling", location: ItemLocation.NPC_BUYBACK_ESCROW })],
    recentPurchases: [{ purchaseRequestId: "buy-0", offerId: "hp", quantity: 3n, totalPrice: 30n, currencyId: "spirit_stone", purchasedAtUnixMs: BigInt(NOW - MIN), undoUntilUnixMs: BigInt(NOW + 4 * MIN), undoable: true }],
    configHash: "cfg-1",
    ...over,
  });

interface Rig {
  readonly net: FakeAssetNet;
  readonly session: AssetSession;
  readonly store: ShopStore;
}

function mount(over: { tab?: "buy" | "sell" | "buyback"; view?: ShopView | null; shopId?: string; buybackOnly?: boolean } = {}): Rig {
  const net = createFakeAssetNet();
  const session = createAssetSession({ net, clock: createFakeClock(0), requestIds: sequentialRequestIds("a"), clientBuild: "test" });
  const store = createShopStore(net);
  session.start();
  net.deliver(
    syncPayload(
      sync({
        full: true,
        configHash: "cfg-1",
        containers: [container(ContainerKind.BAG, "bag", 30, ["eq-1", "st-1"], 3n), container(ContainerKind.QUEST_BAG, "quest", 20, []), container(ContainerKind.EQUIPPED, "equip", 10, []), container(ContainerKind.CHAR_WAREHOUSE, "wh-c", 40, []), container(ContainerKind.ACCOUNT_WAREHOUSE, "wh-a", 40, [])],
        items: [instance("eq-1", { version: 5n, nameKey: "cfg.item.eq_sword", qualityId: "ling" })],
        stacks: [stack("st-1", 12n, { version: 2n, nameKey: "cfg.item.mat_herb", qualityId: "fan" })],
        wallets: [wallet("spirit_stone", 1234n)],
      }),
    ),
    net.sentOf("assetViewRequest")[0]?.requestId,
  );
  render(<ConnectedShopWindow session={session} store={store} catalog={CATALOG} shopId={over.shopId ?? "shop_1"} {...(over.buybackOnly === true ? { buybackOnly: true } : {})} npcEntityId={NPC} nowMs={NOW} initialTab={over.tab ?? "buy"} closedReason={null} inline initial={{ x: 0, y: 0 }} onClose={vi.fn()} />);
  if (over.view !== null) act(() => net.deliver({ case: "shopView", value: over.view ?? shopView() }, net.sentOf("shopViewRequest")[0]?.requestId));
  return { net, session, store };
}

const commands = (net: FakeAssetNet): AssetCommand[] => net.sentOf("assetCommand").map((s) => s.payload.value as AssetCommand);
const row = (id: string): HTMLElement => document.querySelector(`[data-offer-id='${id}']`) as HTMLElement;
const dialog = (name: string): HTMLElement => screen.getByRole("dialog", { name });
const lastViewRequestId = (net: FakeAssetNet): string => net.sentOf("shopViewRequest").at(-1)?.requestId ?? "";

function startBuy(): void {
  fireEvent.click(row("hp"));
  fireEvent.click(within(screen.getByTestId("shop-detail")).getByRole("button", { name: tsp("loc.ui.shop.buy") }));
}

describe("只有出售回购、没有商店的 NPC（黑水泽乌澄，后端 2026-12-25）", () => {
  it("不向服务端要商店视图，只有出售与回购两个页签，不显示错误", () => {
    const { net } = mount({ shopId: "", buybackOnly: true, tab: "sell", view: null });
    expect(net.sentOf("shopViewRequest")).toHaveLength(0);
    const tabs = screen.getAllByRole("tab").map((t) => t.textContent);
    expect(tabs).toEqual([tsp("loc.ui.shop.tab.sell"), tsp("loc.ui.shop.tab.buyback")]);
    expect(document.querySelector("[data-state='error']")).toBeNull();
  });

  it("回购页取资产视图里的回购列表（AssetViewSync.buyback 与托管物品详情）", () => {
    const { net } = mount({ shopId: "", buybackOnly: true, tab: "buyback", view: null });
    act(() =>
      net.deliver(
        syncPayload(
          sync({
            full: false,
            stacks: [stack("bst-9", 2n, { nameKey: "cfg.item.herb_sold", qualityId: "ling", location: ItemLocation.NPC_BUYBACK_ESCROW })],
            buyback: { entries: [{ buybackEntryId: "bb-9", itemId: "bst-9", price: 6n, currencyId: "spirit_stone", soldAtUnixMs: BigInt(NOW - MIN), expiresAtUnixMs: BigInt(NOW + 60 * MIN) }], count: 1, limit: 30 },
          }),
        ),
      ),
    );
    expect(screen.getByTestId("shop-tabs").textContent).toContain("名:cfg.item.herb_sold");
  });

  it("出售页照常向服务端要出售预览（带 NPC）", () => {
    const { net } = mount({ shopId: "", buybackOnly: true, tab: "sell", view: null });
    expect(net.sentOf("shopSellPreviewRequest").at(-1)?.payload.value).toMatchObject({ npcEntityId: NPC });
  });
});

describe("商店窗口接资产会话（P2-C07）", () => {
  it("背包取自资产视图，作为另一扇窗口停靠在商店右侧，格数等于背包容量（窗口规格 7）", () => {
    mount();
    const bag = screen.getByTestId("shop-grid-bag");
    expect(bag.querySelectorAll(".ui-slot")).toHaveLength(30);
    expect(bag.querySelectorAll(".ui-slot[data-state='ready']")).toHaveLength(2);
  });

  it("打开时向服务端要商店视图（带 shop_id 与 NPC）；视图回来前显示加载中", () => {
    const { net } = mount({ view: null });
    expect(net.sentOf("shopViewRequest")[0]?.payload.value).toMatchObject({ shopId: "shop_1", npcEntityId: NPC });
    expect(screen.getByRole("dialog", { name: tsp("loc.ui.shop.title") }).querySelector("[data-state='loading']")).not.toBeNull();
  });

  it("商品行：名称、单价、限购余量取自服务端视图；持有量在底栏；不可购买的原因在详情里", () => {
    mount();
    expect(row("hp").textContent).toContain("名:cfg.item.hp");
    expect(row("hp").textContent).toContain(tsp("loc.ui.shop.price", { currency: tsp("loc.ui.shop.currency.lingshi"), amount: 10n }));
    expect(row("hp").textContent).toContain(tsp("loc.ui.shop.limit_short", { remaining: 27, total: 30 }));
    expect(screen.getByTestId("shop-wallet").textContent).toBe(tsp("loc.ui.shop.my_wallet", { currency: tsp("loc.ui.shop.currency.lingshi"), amount: 1234n }));
    // 还没买过、只是现在买不了：用商店自己的短原因，不用命令失败文案（“没有扣款、物品没有变化”）。
    expect(row("ref").textContent).not.toContain(tsp("loc.ui.shop.unavailable.limit"));
    fireEvent.click(row("ref"));
    expect(screen.getByTestId("shop-detail").textContent).toContain(tsp("loc.ui.shop.unavailable.limit"));
    expect(screen.getByTestId("shop-detail").textContent).not.toContain("没有扣款");
  });

  it("钱不够、背包满、商品下架、售罄：各用商店的短原因，只在详情的购买按钮下出现一次，行里不出现", () => {
    const cases: readonly [
      ErrorCode,
      "loc.ui.shop.unavailable.wallet" | "loc.ui.shop.unavailable.bag" | "loc.ui.shop.unavailable.offer_gone" | "loc.ui.shop.unavailable.stock",
    ][] = [
      [ErrorCode.WALLET_INSUFFICIENT, "loc.ui.shop.unavailable.wallet"],
      [ErrorCode.BAG_FULL, "loc.ui.shop.unavailable.bag"],
      [ErrorCode.SHOP_OFFER_NOT_FOUND, "loc.ui.shop.unavailable.offer_gone"],
      // ISS-300②：售罄单独一个码。
      [ErrorCode.SHOP_STOCK_EXHAUSTED, "loc.ui.shop.unavailable.stock"],
    ];
    for (const [code, key] of cases) {
      mount({ view: shopView({ offers: [offerInit({ maxQuantity: 0, available: false, unavailableErrorCode: code })] }) });
      const text = tsp(key);
      expect(row("hp").textContent).not.toContain(text);
      fireEvent.click(row("hp"));
      const detail = screen.getByTestId("shop-detail").textContent ?? "";
      expect(detail.split(text).length - 1).toBe(1);
      cleanup();
    }
  });

  it("视图带不可购买原因（战斗中、死亡、读条中等，总指挥 2026-12-14）：商品照列，购买按钮全部置灰，详情显示该状态的短原因一次", () => {
    const cases: readonly [ErrorCode, "loc.ui.shop.unavailable.combat" | "loc.ui.shop.unavailable.dead" | "loc.ui.shop.unavailable.channeling" | "loc.ui.shop.unavailable.busy"][] = [
      [ErrorCode.WORLD_IN_COMBAT, "loc.ui.shop.unavailable.combat"],
      [ErrorCode.WORLD_ENTITY_DEAD, "loc.ui.shop.unavailable.dead"],
      [ErrorCode.WORLD_CHANNELING, "loc.ui.shop.unavailable.channeling"],
      [ErrorCode.WORLD_BUSY, "loc.ui.shop.unavailable.busy"],
    ];
    for (const [code, key] of cases) {
      const { net } = mount({ view: shopView({ purchaseBlockedReason: code }) });
      expect(row("hp").textContent).toContain("名:cfg.item.hp");
      fireEvent.click(row("hp"));
      const detail = screen.getByTestId("shop-detail");
      const text = tsp(key);
      expect((detail.textContent ?? "").split(text).length - 1).toBe(1);
      const buy = within(detail).getByRole("button", { name: tsp("loc.ui.shop.buy") });
      expect(buy.getAttribute("aria-disabled")).toBe("true");
      fireEvent.click(buy);
      expect(commands(net)).toHaveLength(0);
      cleanup();
    }
  });

  it("视图不带不可购买原因（UNSPECIFIED）时购买按钮可用", () => {
    mount();
    fireEvent.click(row("hp"));
    const buy = within(screen.getByTestId("shop-detail")).getByRole("button", { name: tsp("loc.ui.shop.buy") });
    expect(buy.getAttribute("aria-disabled")).not.toBe("true");
  });

  it("购买：命令带 shop_id、offer_id、offer_version、expected_price；连点只发一条；回 SUCCESS 后确认框关闭并重新取视图", () => {
    const { net } = mount();
    startBuy();
    const ok = within(dialog(tsp("loc.ui.shop.confirm.title"))).getByRole("button", { name: tsp("loc.ui.shop.confirm.ok") });
    fireEvent.click(ok);
    fireEvent.click(ok);
    fireEvent.click(ok);
    const sent = commands(net);
    expect(sent).toHaveLength(1);
    expect(sent[0]?.operation).toBe(AssetOperation.SHOP_BUY);
    expect(sent[0]?.body.value).toMatchObject({ shopId: "shop_1", offerId: "hp", offerVersion: 1, quantity: 1n, expectedPrice: 10n, currencyId: "spirit_stone", npcEntityId: NPC });
    const viewRequests = net.sentOf("shopViewRequest").length;
    act(() => net.deliver(resultPayload(result(sent[0]?.requestId ?? "", AssetResult.SUCCESS, { operation: AssetOperation.SHOP_BUY })), sent[0]?.requestId));
    expect(screen.queryByRole("dialog", { name: tsp("loc.ui.shop.confirm.title") })).toBeNull();
    expect(net.sentOf("shopViewRequest").length).toBe(viewRequests + 1);
  });

  it("价格已变化：提示新价、关闭旧价确认框、重新取商店视图，不自动重试购买", () => {
    const { net } = mount();
    startBuy();
    fireEvent.click(within(dialog(tsp("loc.ui.shop.confirm.title"))).getByRole("button", { name: tsp("loc.ui.shop.confirm.ok") }));
    const req = commands(net)[0]?.requestId ?? "";
    const before = net.sentOf("shopViewRequest").length;
    act(() => net.deliver(resultPayload(result(req, AssetResult.REJECTED, { operation: AssetOperation.SHOP_BUY, errorCode: ErrorCode.SHOP_PRICE_CHANGED })), req));
    expect(screen.getByTestId("shop-price-changed")).toBeTruthy();
    expect(screen.queryByRole("dialog", { name: tsp("loc.ui.shop.confirm.title") })).toBeNull();
    expect(net.sentOf("shopViewRequest").length).toBe(before + 1);
    expect(commands(net)).toHaveLength(1);
    act(() => net.deliver({ case: "shopView", value: shopView({ offers: [offerInit({ offerVersion: 2, unitPrice: 15n })] }) }, lastViewRequestId(net)));
    expect(row("hp").textContent).toContain(tsp("loc.ui.shop.price", { currency: tsp("loc.ui.shop.currency.lingshi"), amount: 15n }));
    // 按新价再买：命令带新版本与新价。
    startBuy();
    fireEvent.click(within(dialog(tsp("loc.ui.shop.confirm.title"))).getByRole("button", { name: tsp("loc.ui.shop.confirm.ok") }));
    expect(commands(net)[1]?.body.value).toMatchObject({ offerVersion: 2, expectedPrice: 15n });
    expect(screen.queryByTestId("shop-price-changed")).toBeNull();
  });

  it("其他被拒：确认框显示服务端原因，不自动重发；关闭确认框后清掉结果", () => {
    const { net, session } = mount();
    startBuy();
    fireEvent.click(within(dialog(tsp("loc.ui.shop.confirm.title"))).getByRole("button", { name: tsp("loc.ui.shop.confirm.ok") }));
    const req = commands(net)[0]?.requestId ?? "";
    act(() => net.deliver(resultPayload(result(req, AssetResult.REJECTED, { operation: AssetOperation.SHOP_BUY, errorCode: ErrorCode.SHOP_LIMIT_REACHED })), req));
    expect(dialog(tsp("loc.ui.shop.confirm.title")).dataset["state"]).toBe("error");
    expect(commands(net)).toHaveLength(1);
    fireEvent.click(within(dialog(tsp("loc.ui.shop.confirm.title"))).getByRole("button", { name: "取消" }));
    expect(session.get().commands.has("shop-buy:hp")).toBe(false);
  });

  it("误购撤销：只显示服务端判定可撤销的最近一笔，按下发撤销命令（带原购买的 request_id）", () => {
    const { net } = mount();
    fireEvent.click(within(screen.getByTestId("shop-undo")).getByRole("button", { name: tsp("loc.ui.shop.undo.button") }));
    expect(commands(net)[0]?.operation).toBe(AssetOperation.SHOP_BUY_UNDO);
    expect(commands(net)[0]?.body.value).toMatchObject({ purchaseRequestId: "buy-0", npcEntityId: NPC });
  });

  it("服务端说不可撤销时不显示撤销入口", () => {
    mount({ view: shopView({ recentPurchases: [{ purchaseRequestId: "buy-0", offerId: "hp", quantity: 3n, totalPrice: 30n, currencyId: "spirit_stone", purchasedAtUnixMs: BigInt(NOW), undoUntilUnixMs: BigInt(NOW + 4 * MIN), undoable: false, undoBlockErrorCode: ErrorCode.SHOP_UNDO_NOT_ELIGIBLE }] }) });
    expect(screen.queryByTestId("shop-undo")).toBeNull();
  });

  it("出售：打开出售页先向服务端要整个背包的预览，单价与阻止原因取预览；所选物品的预览回来后才能出售", () => {
    const { net } = mount({ tab: "sell" });
    const pv = net.sentOf("shopSellPreviewRequest");
    expect(pv).toHaveLength(1);
    expect(pv[0]?.payload.value).toMatchObject({ npcEntityId: NPC, items: [{ itemId: "eq-1", amount: 1n }, { itemId: "st-1", amount: 12n }] });
    act(() =>
      net.deliver(
        { case: "shopSellPreview", value: create(ShopSellPreviewSchema, { total: 17n, sellable: true, buybackCount: 3, buybackLimit: 30, lines: [{ itemId: "eq-1", amount: 1n, unitPrice: 5n, subtotal: 5n }, { itemId: "st-1", amount: 12n, unitPrice: 1n, subtotal: 12n }] }) },
        pv[0]?.requestId,
      ),
    );
    expect(document.querySelector("[data-sell-id='eq-1']")?.textContent).toContain(tsp("loc.ui.shop.sell.price", { price: tsp("loc.ui.shop.price", { currency: tsp("loc.ui.shop.currency.lingshi"), amount: 5n }) }));
    expect(document.querySelector("[data-sell-id='st-1']")?.textContent).toContain("12");
  });

  it("出售预览请求失败：显示服务端原因与“重试”，按重试重新要预览", () => {
    const { net } = mount({ tab: "sell" });
    act(() => net.deliver({ case: "error", value: { code: ErrorCode.WORLD_NPC_OUT_OF_RANGE } as never }, net.sentOf("shopSellPreviewRequest")[0]?.requestId));
    expect(document.body.textContent).toContain(lookupCopy(errorCopyKey(ErrorCode.WORLD_NPC_OUT_OF_RANGE)));
    expect(document.body.textContent).not.toContain(tsp("loc.ui.shop.sell.verifying"));
    fireEvent.click(screen.getByRole("button", { name: tsp("loc.ui.shop.sell.retry_preview") }));
    expect(net.sentOf("shopSellPreviewRequest")).toHaveLength(2);
  });

  it("出售：取消勾选后换一份预览；挤掉的回购条数取服务端的 evict_count；确认后命令带预览的合计", () => {
    const { net } = mount({ tab: "sell" });
    const all = net.sentOf("shopSellPreviewRequest")[0]?.requestId;
    act(() => net.deliver({ case: "shopSellPreview", value: create(ShopSellPreviewSchema, { total: 17n, sellable: true, lines: [{ itemId: "eq-1", amount: 1n, unitPrice: 5n, subtotal: 5n }, { itemId: "st-1", amount: 12n, unitPrice: 1n, subtotal: 12n, blockReason: SellBlockReason.UNSPECIFIED }] }) }, all));
    fireEvent.click(screen.getByRole("checkbox", { name: "名:cfg.item.mat_herb" }));
    const pv = net.sentOf("shopSellPreviewRequest");
    expect(pv).toHaveLength(2);
    expect(pv[1]?.payload.value).toMatchObject({ items: [{ itemId: "eq-1", amount: 1n }] });
    // 回复前不能出售。
    expect(screen.getByRole("button", { name: tsp("loc.ui.shop.sell.button") }).getAttribute("aria-disabled")).toBe("true");
    act(() => net.deliver({ case: "shopSellPreview", value: create(ShopSellPreviewSchema, { total: 5n, sellable: true, evictCount: 2, buybackCount: 29, buybackLimit: 30, lines: [{ itemId: "eq-1", amount: 1n, unitPrice: 5n, subtotal: 5n }] }) }, pv[1]?.requestId));
    fireEvent.click(screen.getByRole("button", { name: tsp("loc.ui.shop.sell.button") }));
    const d = dialog(tsp("loc.ui.shop.sell.confirm.title"));
    fireEvent.click(within(d).getByRole("checkbox", { name: tsp("loc.ui.shop.sell.overflow_ack", { count: 2 }) }));
    fireEvent.click(within(d).getByRole("button", { name: tsp("loc.ui.shop.sell.confirm.ok") }));
    const sent = commands(net);
    expect(sent).toHaveLength(1);
    expect(sent[0]?.operation).toBe(AssetOperation.SHOP_SELL);
    expect(sent[0]?.body.value).toMatchObject({ expectedTotal: 5n, npcEntityId: NPC, items: [{ itemId: "eq-1", amount: 1n }] });
    expect(sent[0]?.expectedVersions.map((e) => [e.targetId, e.version])).toEqual([["eq-1", 5n]]);
  });

  it("出售阻止原因按服务端预览显示（任务物品、测试标记等），不能勾选", () => {
    const { net } = mount({ tab: "sell" });
    act(() => net.deliver({ case: "shopSellPreview", value: create(ShopSellPreviewSchema, { total: 5n, lines: [{ itemId: "eq-1", amount: 1n, unitPrice: 5n, subtotal: 5n }, { itemId: "st-1", amount: 12n, blockReason: SellBlockReason.NOT_BUYABLE }] }) }, net.sentOf("shopSellPreviewRequest")[0]?.requestId));
    // 不收购的折进末尾一行“n 件不可出售”（巡检 2026-12-29）。
    expect(screen.queryByRole("checkbox", { name: "名:cfg.item.mat_herb" })).toBeNull();
    expect(screen.getByTestId("shop-sell-unsellable").textContent).toBe(tsp("loc.ui.shop.sell.unsellable", { count: 1 }));
  });

  it("回购：条目、回购价、数量取服务端视图；确认后命令带条目 ID 与回购价；用量取服务端的 count 与 limit", () => {
    const { net } = mount({ tab: "buyback" });
    expect(screen.getByTestId("shop-buyback-usage").textContent).toBe(tsp("loc.ui.shop.buyback.usage", { used: 3, capacity: 30 }));
    const entry = document.querySelector("[data-entry-id='bb-1']") as HTMLElement;
    expect(entry.textContent).toContain("名:cfg.item.herb_sold");
    fireEvent.click(within(entry).getByRole("button", { name: tsp("loc.ui.shop.buyback.button") }));
    fireEvent.click(within(dialog(tsp("loc.ui.shop.buyback.confirm.title"))).getByRole("button", { name: tsp("loc.ui.shop.buyback.confirm.ok") }));
    expect(commands(net)[0]?.operation).toBe(AssetOperation.SHOP_BUYBACK);
    expect(commands(net)[0]?.body.value).toMatchObject({ buybackEntryId: "bb-1", expectedPrice: 2n, npcEntityId: NPC, currencyId: "spirit_stone" });
  });

  it("服务端说这个 NPC 现在不可用时，窗口显示禁用原因", () => {
    mount({ view: shopView({ access: ShopAccess.NPC_UNAVAILABLE }) });
    expect(screen.getByRole("dialog", { name: tsp("loc.ui.shop.title") }).textContent).toContain(tsp("loc.ui.shop.access.unavailable"));
  });

  it("取商店视图失败时显示错误态，可重试", () => {
    const { net } = mount({ view: null });
    act(() => net.deliver({ case: "error", value: { code: ErrorCode.UNAVAILABLE } as never }, net.sentOf("shopViewRequest")[0]?.requestId));
    expect(screen.getByRole("dialog", { name: tsp("loc.ui.shop.title") }).querySelector("[data-state='error']")).not.toBeNull();
  });
});

// 商店只从 NPC 交互打开，必须带商店 ID（总指挥 2026-12-08）。没有商店 ID 时不向服务端要视图，直接显示错误态，不停在“加载中”。
describe("没有商店 ID", () => {
  it("显示错误态与“请从商人处打开”文案，不发商店视图请求", () => {
    const { net } = mount({ view: null, shopId: "" });
    const root = screen.getByRole("dialog", { name: tsp("loc.ui.shop.title") });
    expect(root.querySelector("[data-state='error']")).not.toBeNull();
    expect(root.textContent).toContain(tsp("loc.ui.shop.no_shop"));
    expect(net.sentOf("shopViewRequest")).toHaveLength(0);
  });
});

// 后端 302d198c：ShopOffer.icon_asset_id = 25，取模板原值；没给的商品格画名称首字。
describe("商品图标", () => {
  it("取 ShopOffer.icon_asset_id；空时不给", () => {
    const view = shopView({ offers: [offerInit({ iconAssetId: "ITM_HPPOWDER_DEFAULT_ICON_V001" }), offerInit({ offerId: "ref", iconAssetId: "" })] });
    const assets = applyAssetViewSync(EMPTY_ASSETS, sync({ full: true, wallets: [wallet("spirit_stone", 100n)] }));
    const buy = shopBuyViewFrom(view, assets, CATALOG, false);
    expect(buy?.offers.map((o) => o.iconId)).toEqual(["ITM_HPPOWDER_DEFAULT_ICON_V001", undefined]);
  });
});
