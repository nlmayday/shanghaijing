// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { t } from "../../../i18n";
import { tsp } from "../../../i18n/shop";
import { ShopWindow, type ShopWindowProps } from "./ShopWindow";
import { BUY, BUYBACK, NOW, offer, SELL } from "./test-helpers";

afterEach(cleanup);

const props = (over: Partial<ShopWindowProps> = {}): ShopWindowProps => ({
  phase: "ready",
  initialTab: "buy",
  buy: BUY,
  sell: SELL,
  buyback: BUYBACK,
  nowMs: NOW,
  submit: { state: "idle" },
  closedReason: null,
  inline: true,
  initial: { x: 0, y: 0 },
  onClose: vi.fn(),
  onBuy: vi.fn(),
  onUndo: vi.fn(),
  onSell: vi.fn(),
  onBuyback: vi.fn(),
  ...over,
});

const open = (over: Partial<ShopWindowProps> = {}): { props: ShopWindowProps; rerender: (o: Partial<ShopWindowProps>) => void } => {
  const p = props(over);
  const r = render(<ShopWindow {...p} />);
  return { props: p, rerender: (o) => r.rerender(<ShopWindow {...p} {...o} />) };
};

const win = (): HTMLElement => screen.getByRole("dialog", { name: tsp("loc.ui.shop.title") });
const row = (id: string): HTMLElement => win().querySelector(`[data-offer-id='${id}']`) as HTMLElement;
const confirmDialog = (): HTMLElement => screen.getByRole("dialog", { name: tsp("loc.ui.shop.confirm.title") });
const lingshi = (amount: number | bigint): string => tsp("loc.ui.shop.price", { currency: tsp("loc.ui.shop.currency.lingshi"), amount });

/** 选中一行商品并按“购买”打开确认框。 */
const startBuy = (id: string): void => {
  fireEvent.click(row(id));
  fireEvent.click(within(win().querySelector("[data-testid='shop-detail']") as HTMLElement).getByRole("button", { name: tsp("loc.ui.shop.buy") }));
};

describe("NPC 商店 UI-SHOP-001 购买页（P2 界面骨架）", () => {
  // 总指挥 2026-12-26：没选商品时详情栏空了一大块；打开时默认选中第一件，显示它的详情。
  it("打开时默认选中第一件商品，详情栏显示它；点别的就换成别的", () => {
    open();
    const first = BUY.offers[0];
    const second = BUY.offers[1];
    expect(first).toBeDefined();
    expect(row(first?.offerId ?? "").dataset["selected"]).toBe("true");
    expect(screen.getByTestId("shop-detail").textContent).toContain(first?.name ?? "?");
    expect(screen.getByTestId("shop-detail").textContent).not.toContain(tsp("loc.ui.shop.pick_hint"));
    if (second === undefined) return;
    fireEvent.click(row(second.offerId));
    expect(row(first?.offerId ?? "").dataset["selected"]).toBeUndefined();
    expect(screen.getByTestId("shop-detail").textContent).toContain(second.name);
  });

  it("一个窗口三个标签页：购买是 UI-SHOP-001，出售与回购是 UI-SHOP-002；切换时报告调用方", () => {
    const onTabChange = vi.fn();
    open({ onTabChange });
    expect(win().querySelector("[data-screen='UI-SHOP-001']")).not.toBeNull();
    fireEvent.click(screen.getByRole("tab", { name: tsp("loc.ui.shop.tab.sell") }));
    expect(onTabChange).toHaveBeenCalledWith("sell");
    expect(win().querySelector("[data-screen='UI-SHOP-002'][data-shop-tab='sell']")).not.toBeNull();
    fireEvent.click(screen.getByRole("tab", { name: tsp("loc.ui.shop.tab.buyback") }));
    expect(win().querySelector("[data-screen='UI-SHOP-002'][data-shop-tab='buyback']")).not.toBeNull();
  });

  // 总指挥 2026-12-14：行只留名称与“单价 + 限购余量”两行，其余挪到右侧详情；持有量只在底栏显示一次。
  it("商品行只有两行：名称；单价与限购简写。持有量、绑定与去向、重置时间都不在行里", () => {
    open();
    const hp = row("hp");
    const lines = hp.querySelectorAll(".shop-row__text > *");
    expect(lines).toHaveLength(2);
    expect(lines[0]?.textContent).toBe("hp-powder");
    expect(lines[1]?.textContent).toContain(lingshi(10));
    expect(lines[1]?.textContent).toContain(tsp("loc.ui.shop.limit_short", { remaining: 30, total: 30 }));
    for (const gone of [tsp("loc.ui.shop.bound"), tsp("loc.ui.shop.dest.bag"), "持有"]) expect(hp.textContent).not.toContain(gone);
    expect(hp.textContent).not.toContain(tsp("loc.ui.shop.reset", { time: tsp("loc.ui.shop.duration", { hours: 3, minutes: 20 }) }));
  });

  it("不限购的商品第二行只有单价", () => {
    open({ buy: { ...BUY, offers: [offer("hp", { name: "hp-powder", limit: null })] } });
    expect(row("hp").querySelectorAll(".shop-row__text > *")[1]?.textContent).toBe(lingshi(10));
  });

  it("钱不够买一件时单价标红（data-short），够的不标；右侧详情的单价一致", () => {
    open({ buy: { ...BUY, wallet: { lingshi: 15n } } });
    expect(row("hp").querySelector(".shop-row__price")?.getAttribute("data-short")).toBeNull();
    expect(row("ref").querySelector(".shop-row__price")?.getAttribute("data-short")).toBe("true");
    const detailPrice = (): Element | null => screen.getByTestId("shop-detail").querySelector(".shop-row__price");
    fireEvent.click(row("hp"));
    expect(detailPrice()?.getAttribute("data-short")).toBeNull();
    fireEvent.click(row("ref"));
    expect(detailPrice()?.getAttribute("data-short")).toBe("true");
  });

  it("右侧详情：绑定与去向、限购全称与重置时间", () => {
    open();
    fireEvent.click(row("hp"));
    const detail = screen.getByTestId("shop-detail").textContent ?? "";
    expect(detail).toContain(tsp("loc.ui.shop.bound"));
    expect(detail).toContain(tsp("loc.ui.shop.dest.bag"));
    expect(detail).toContain(tsp("loc.ui.shop.limit", { period: tsp("loc.ui.shop.period.daily"), remaining: 30, total: 30 }));
    expect(detail).toContain(tsp("loc.ui.shop.reset", { time: tsp("loc.ui.shop.duration", { hours: 3, minutes: 20 }) }));
    fireEvent.click(row("ref"));
    expect(screen.getByTestId("shop-detail").textContent).toContain(tsp("loc.ui.shop.dest.stash"));
  });

  it("底栏固定显示一次“我的灵石”，各标签页都在", () => {
    open();
    const wallet = screen.getByTestId("shop-wallet");
    expect(wallet.textContent).toBe(tsp("loc.ui.shop.my_wallet", { currency: tsp("loc.ui.shop.currency.lingshi"), amount: 1234n }));
    expect(win().textContent).not.toContain("持有");
    fireEvent.click(screen.getByRole("tab", { name: tsp("loc.ui.shop.tab.sell") }));
    expect(screen.getByTestId("shop-wallet")).not.toBeNull();
  });

  it("标题带店主名：商店 · 顾长林；没有店主名时只写商店", () => {
    open({ npcName: "顾长林" });
    expect(screen.getByRole("dialog", { name: tsp("loc.ui.shop.title_npc", { npc: "顾长林" }) })).not.toBeNull();
  });

  it("数量不能超过服务端给的上限（限购、余额、背包容量三者最小），到上限时说明原因", () => {
    open();
    fireEvent.click(row("ref"));
    const input = screen.getByRole("textbox", { name: tsp("loc.ui.shop.quantity") }) as HTMLInputElement;
    fireEvent.change(input, { target: { value: "99" } });
    expect(input.value).toBe("2");
    expect(win().textContent).toContain(tsp("loc.ui.shop.max.limit"));
    cleanup();
    open({ buy: { ...BUY, offers: [offer("hp", { maxQuantity: 4, maxReason: "balance" })] } });
    fireEvent.click(row("hp"));
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.quantity.max") }));
    expect((screen.getByRole("textbox", { name: tsp("loc.ui.shop.quantity") }) as HTMLInputElement).value).toBe("4");
    expect(win().textContent).toContain(tsp("loc.ui.shop.max.balance"));
  });

  it("上限为 0 时购买按钮禁用并说明原因（背包已满）", () => {
    open({ buy: { ...BUY, offers: [offer("hp", { maxQuantity: 0, maxReason: "capacity" })] } });
    fireEvent.click(row("hp"));
    const buy = within(screen.getByTestId("shop-detail")).getByRole("button", { name: tsp("loc.ui.shop.buy") });
    expect(buy.getAttribute("aria-disabled")).toBe("true");
    expect(screen.getByTestId("shop-detail").textContent).toContain(tsp("loc.ui.shop.max.capacity"));
  });

  it("确认框列出对象、数量、单价与去向，并提示合并堆叠后不能快捷撤销；确认后只报告购买意图", () => {
    const { props: p } = open();
    startBuy("hp");
    const d = confirmDialog();
    expect(d.querySelector("[data-fact='object']")?.textContent).toContain("hp-powder");
    expect(d.querySelector("[data-fact='quantity']")?.textContent).toContain(tsp("loc.ui.shop.confirm.quantity", { n: 1 }));
    // 总指挥 2026-12-14：一件写“总价 灵石 10”，不写“以服务端结算为准”这类开发用语。
    expect(d.querySelector("[data-fact='cost']")?.textContent).toContain(tsp("loc.ui.shop.confirm.cost_one", { total: lingshi(10) }));
    expect(d.textContent).not.toContain("服务端");
    expect(d.querySelector("[data-fact='result']")?.textContent).toContain(tsp("loc.ui.shop.confirm.result.bag"));
    expect(d.textContent).toContain(tsp("loc.ui.shop.confirm.merge_note"));
    fireEvent.click(within(d).getByRole("button", { name: tsp("loc.ui.shop.confirm.ok") }));
    expect(p.onBuy).toHaveBeenCalledWith("hp", 1, expect.any(String));
  });

  it("买多件时费用写成“灵石 10 × 3 = 30”", () => {
    open();
    fireEvent.click(row("hp"));
    fireEvent.click(within(screen.getByTestId("shop-detail")).getByRole("button", { name: t("loc.ui.quantity.increase") }));
    fireEvent.click(within(screen.getByTestId("shop-detail")).getByRole("button", { name: t("loc.ui.quantity.increase") }));
    fireEvent.click(within(screen.getByTestId("shop-detail")).getByRole("button", { name: tsp("loc.ui.shop.buy") }));
    expect(confirmDialog().querySelector("[data-fact='cost']")?.textContent).toContain(tsp("loc.ui.shop.confirm.cost_many", { price: lingshi(10), n: 3, total: 30n }));
  });

  it("服务端标出会与已有堆叠合并时，确认框用警示说明合并后不能快捷撤销", () => {
    open({ buy: { ...BUY, offers: [offer("hp", { mergesIntoStack: true })] } });
    startBuy("hp");
    expect(confirmDialog().querySelector("[data-merge='warn']")?.textContent).toBe(tsp("loc.ui.shop.confirm.merge_warn"));
  });

  it("购买按钮连点只发一条命令", () => {
    const { props: p } = open();
    startBuy("hp");
    const ok = within(confirmDialog()).getByRole("button", { name: tsp("loc.ui.shop.confirm.ok") });
    fireEvent.click(ok);
    fireEvent.click(ok);
    fireEvent.click(ok);
    expect(p.onBuy).toHaveBeenCalledTimes(1);
  });

  it("结果未知时确认框只能查询结果；服务端回 SUCCESS 后确认框关闭", () => {
    const { rerender } = open();
    startBuy("hp");
    rerender({ submit: { state: "querying" } });
    expect(confirmDialog().dataset["state"]).toBe("querying");
    rerender({ submit: { state: "success" } });
    expect(screen.queryByRole("dialog", { name: tsp("loc.ui.shop.confirm.title") })).toBeNull();
  });

  it("服务端返回价格已变化：显示提示与新价、关闭旧价的确认框，不自动重试", () => {
    const { props: p, rerender } = open();
    startBuy("hp");
    rerender({ buy: { ...BUY, priceChanged: true, offers: [offer("hp", { name: "归血散", version: 2, price: 15n })] }, submit: { state: "idle" } });
    expect(screen.getByTestId("shop-price-changed").textContent).toBe(tsp("loc.ui.shop.price_changed"));
    expect(row("hp").textContent).toContain(lingshi(15));
    expect(screen.queryByRole("dialog", { name: tsp("loc.ui.shop.confirm.title") })).toBeNull();
    expect(p.onBuy).not.toHaveBeenCalled();
  });

  it("价格已变化但商品版本没变：同样关闭旧价确认框，并显示提示", () => {
    const { props: p, rerender } = open();
    startBuy("hp");
    rerender({ buy: { ...BUY, priceChanged: true }, submit: { state: "idle" } });
    expect(screen.getByTestId("shop-price-changed")).toBeTruthy();
    expect(screen.queryByRole("dialog", { name: tsp("loc.ui.shop.confirm.title") })).toBeNull();
    expect(p.onBuy).not.toHaveBeenCalled();
  });

  it("服务端标出商品现在买不了（unavailableText）时，显示服务端给的原因，不再套数量上限文案", () => {
    open({ buy: { ...BUY, offers: [offer("hp", { maxQuantity: 0, unavailableText: "服务端说不卖" })] } });
    fireEvent.click(row("hp"));
    expect(screen.getByTestId("shop-detail").textContent).toContain("服务端说不卖");
  });

  it("关闭确认框时报告调用方（清掉上一次命令的结果）", () => {
    const onDismiss = vi.fn();
    open({ onDismiss });
    startBuy("hp");
    fireEvent.click(within(confirmDialog()).getByRole("button", { name: t("loc.ui.common.cancel") }));
    expect(onDismiss).toHaveBeenCalled();
  });

  it("误购撤销入口只在可撤销期内出现，按下报告撤销意图", () => {
    const undo = { orderId: "o1", name: "归血散", quantity: 3, refund: 30n, currency: "lingshi" as const, expiresAtMs: NOW + 4 * 60_000 };
    const { props: p } = open({ buy: { ...BUY, undo } });
    const bar = screen.getByTestId("shop-undo");
    expect(bar.textContent).toContain("归血散");
    // 不足 1 小时只写分钟：“剩余 4 分钟”，不写“0 小时 4 分”。
    expect(bar.textContent).toContain(tsp("loc.ui.shop.duration_min", { minutes: 4 }));
    expect(bar.textContent).not.toContain("0 小时");
    fireEvent.click(within(bar).getByRole("button", { name: tsp("loc.ui.shop.undo.button") }));
    expect(p.onUndo).toHaveBeenCalledWith("o1", expect.any(String));
    cleanup();
    open({ buy: { ...BUY, undo }, nowMs: NOW + 5 * 60_000 });
    expect(screen.queryByTestId("shop-undo")).toBeNull();
  });

  it("进入战斗或离开 NPC 距离：页面禁用并说明原因", () => {
    open({ closedReason: "combat" });
    expect(win().textContent).toContain(tsp("loc.ui.shop.closed.combat"));
    cleanup();
    open({ closedReason: "distance" });
    expect(win().textContent).toContain(tsp("loc.ui.shop.closed.distance"));
  });

  it("五种状态：加载、首次空、正常、错误、禁用", () => {
    open({ phase: "loading", buy: null });
    expect(within(win()).getByRole("status").textContent).toContain(t("loc.ui.common.loading"));
    cleanup();
    open({ buy: { ...BUY, offers: [] } });
    expect(screen.getByTestId("shop-first-empty").textContent).toBe(tsp("loc.ui.shop.first_empty.buy"));
    cleanup();
    open({ phase: "error", errorText: "坏了" });
    expect(win().textContent).toContain("坏了");
    cleanup();
    open({ phase: "disabled", disabledReason: "维护中" });
    expect(win().textContent).toContain("维护中");
  });
});

describe("商品格图标占位（总指挥 2026-12-14）", () => {
  it("没有图标的商品画名称首字，不留空格子", () => {
    open();
    expect(row("hp").querySelector("[data-placeholder]")?.textContent).toBe("h");
  });
});
