// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { tsp } from "../../../i18n/shop";
import { ShopWindow, type ShopWindowProps } from "./ShopWindow";
import { BUY, BUYBACK, entry, NOW, SELL, selection, sellItem } from "./test-helpers";

afterEach(cleanup);

const open = (over: Partial<ShopWindowProps> = {}): ShopWindowProps => {
  const p: ShopWindowProps = {
    phase: "ready",
    initialTab: "sell",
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
  };
  render(<ShopWindow {...p} />);
  return p;
};

const box = (name: string): HTMLInputElement => screen.getByRole("checkbox", { name }) as HTMLInputElement;
const sellRow = (id: string): HTMLElement => document.querySelector(`[data-sell-id='${id}']`) as HTMLElement;
const lingshi = (amount: number | bigint): string => tsp("loc.ui.shop.price", { currency: tsp("loc.ui.shop.currency.lingshi"), amount });

describe("出售页 UI-SHOP-002（P2 界面骨架）", () => {
  it("批量出售默认只选中未锁定、可出售的凡品与灵品；其余禁用并说明原因", () => {
    open();
    expect(box("iron-sword").checked).toBe(true);
    expect(box("bracer").checked).toBe(true);
    expect(box("bao-sword").checked).toBe(false);
    expect(box("bao-sword").disabled).toBe(true);
    expect(sellRow("s3").textContent).toContain(tsp("loc.ui.shop.sell.block.high_value"));
    expect(box("locked-blade").disabled).toBe(true);
    expect(sellRow("s4").textContent).toContain(tsp("loc.ui.shop.sell.block.locked"));
    expect(screen.getByTestId("shop-sell-unsellable").textContent).toBe(tsp("loc.ui.shop.sell.unsellable", { count: 1 }));
    expect(screen.getByTestId("shop-sell-count").textContent).toBe(tsp("loc.ui.shop.sell.selected", { count: 2 }));
    expect(sellRow("s2").textContent).toContain(tsp("loc.ui.shop.sell.price", { price: lingshi(2) }));
  });

  // 巡检 2026-12-29（总指挥裁定 5）：不收购的物品不再一行行列出，折叠成列表末尾一行“n 件不可出售”。
  it("NPC 只收装备（后端 2026-12-25，24§7）：工具栏下写明收购范围；不收购的物品不逐行列出，末尾折成一行", () => {
    open({ sell: { ...SELL, items: [SELL.items[4]!, ...SELL.items.slice(0, 4)] } });
    expect(screen.getByTestId("shop-sell-scope").textContent).toBe(tsp("loc.ui.shop.sell.scope_note"));
    const ids = [...document.querySelectorAll("[data-sell-id]")].map((e) => e.getAttribute("data-sell-id"));
    expect(ids).toEqual(["s1", "s2", "s3", "s4"]);
    expect(document.querySelector(".shop__list > li:last-child")?.getAttribute("data-testid")).toBe("shop-sell-unsellable");
  });

  it("宝品以上点了也选不进；清空后按默认重选只回到凡品与灵品", () => {
    open();
    fireEvent.click(box("bao-sword"));
    expect(box("bao-sword").checked).toBe(false);
    fireEvent.click(screen.getByRole("button", { name: tsp("loc.ui.shop.sell.clear") }));
    expect(box("iron-sword").checked).toBe(false);
    fireEvent.click(screen.getByRole("button", { name: tsp("loc.ui.shop.sell.reset") }));
    expect([box("iron-sword").checked, box("bracer").checked, box("bao-sword").checked]).toEqual([true, true, false]);
  });

  it("出售走确认框，确认后只报告所选实例", () => {
    const p = open({ sell: { ...SELL, selection: selection(["s1"]) } });
    fireEvent.click(box("bracer"));
    fireEvent.click(screen.getByRole("button", { name: tsp("loc.ui.shop.sell.button") }));
    const d = screen.getByRole("dialog", { name: tsp("loc.ui.shop.sell.confirm.title") });
    expect(d.querySelector("[data-fact='quantity']")?.textContent).toContain(tsp("loc.ui.shop.sell.selected", { count: 1 }));
    fireEvent.click(within(d).getByRole("button", { name: tsp("loc.ui.shop.sell.confirm.ok") }));
    expect(p.onSell).toHaveBeenCalledWith(["s1"], expect.any(String));
  });

  it("一件都没选时出售按钮禁用并说明", () => {
    open();
    fireEvent.click(screen.getByRole("button", { name: tsp("loc.ui.shop.sell.clear") }));
    const sell = screen.getByRole("button", { name: tsp("loc.ui.shop.sell.button") });
    expect(sell.getAttribute("aria-disabled")).toBe("true");
    expect(document.body.textContent).toContain(tsp("loc.ui.shop.sell.none_selected"));
  });

  it("回购列表将满时提示；服务端预览说本次会挤掉 N 条时，确认框要求先确认“最早的 N 条回购记录将无法再回购”（ISS-181、DEC-2026-155）", () => {
    open({ sell: { ...SELL, buyback: { used: 29, capacity: 30, nearFull: true }, selection: selection(["s1", "s2"], 1) } });
    expect(screen.getByTestId("shop-sell-near-full").textContent).toBe(tsp("loc.ui.shop.sell.near_full", { used: 29, capacity: 30 }));
    fireEvent.click(screen.getByRole("button", { name: tsp("loc.ui.shop.sell.button") }));
    const d = screen.getByRole("dialog", { name: tsp("loc.ui.shop.sell.confirm.title") });
    expect(within(d).getByRole("checkbox", { name: tsp("loc.ui.shop.sell.overflow_ack", { count: 1 }) })).toBeTruthy();
  });

  it("挤掉的条数以服务端的 evict_count 为准，客户端不自己算：已用与上限再怎么变，都只看预览", () => {
    open({ sell: { ...SELL, buyback: { used: 3, capacity: 30, nearFull: false }, selection: selection(["s1", "s2"], 4) } });
    fireEvent.click(screen.getByRole("button", { name: tsp("loc.ui.shop.sell.button") }));
    const d = screen.getByRole("dialog", { name: tsp("loc.ui.shop.sell.confirm.title") });
    expect(within(d).getByRole("checkbox", { name: tsp("loc.ui.shop.sell.overflow_ack", { count: 4 }) })).toBeTruthy();
  });

  it("evict_count 为 0 时不要求勾选；确认框显示服务端给的出售合计", () => {
    open({ sell: { ...SELL, buyback: { used: 29, capacity: 30, nearFull: true }, selection: selection(["s1", "s2"], 0, 7n) } });
    fireEvent.click(screen.getByRole("button", { name: tsp("loc.ui.shop.sell.button") }));
    const d = screen.getByRole("dialog", { name: tsp("loc.ui.shop.sell.confirm.title") });
    expect(within(d).queryAllByRole("checkbox")).toHaveLength(0);
    expect(d.querySelector("[data-fact='cost']")?.textContent).toContain(lingshi(7n));
  });

  it("服务端还没回所选物品的预览时，出售按钮禁用并说明正在核对，不会在没有 evict_count 时放行", () => {
    open({ sell: { ...SELL, selection: selection(["s2"]) } });
    const sell = screen.getByRole("button", { name: tsp("loc.ui.shop.sell.button") });
    expect(sell.getAttribute("aria-disabled")).toBe("true");
    expect(document.body.textContent).toContain(tsp("loc.ui.shop.sell.verifying"));
  });

  it("预览失败：不再显示“正在核对”，写明原因并给“重试”；出售按钮仍禁用", () => {
    const onRetryPreview = vi.fn();
    open({ sell: { ...SELL, selection: null, previewError: "离 NPC 太远" }, onRetryPreview });
    const sell = screen.getByRole("button", { name: tsp("loc.ui.shop.sell.button") });
    expect(sell.getAttribute("aria-disabled")).toBe("true");
    expect(document.body.textContent).not.toContain(tsp("loc.ui.shop.sell.verifying"));
    expect(document.body.textContent).toContain("离 NPC 太远");
    fireEvent.click(screen.getByRole("button", { name: tsp("loc.ui.shop.sell.retry_preview") }));
    expect(onRetryPreview).toHaveBeenCalledTimes(1);
  });

  it("选择变化时报告调用方，由它向服务端要预览", () => {
    const onSelectionChange = vi.fn();
    open({ onSelectionChange });
    expect(onSelectionChange).toHaveBeenLastCalledWith(["s1", "s2"]);
    fireEvent.click(box("bracer"));
    expect(onSelectionChange).toHaveBeenLastCalledWith(["s1"]);
  });

  it("首次空：没有可出售的物品时说明用途", () => {
    open({ sell: { ...SELL, items: [] } });
    expect(screen.getByTestId("shop-first-empty").textContent).toBe(tsp("loc.ui.shop.first_empty.sell"));
  });
});

describe("回购页 UI-SHOP-002（P2 界面骨架）", () => {
  it("显示回购价、剩余时间与项数上限", () => {
    open({ initialTab: "buyback" });
    expect(screen.getByTestId("shop-buyback-usage").textContent).toBe(tsp("loc.ui.shop.buyback.usage", { used: 3, capacity: 30 }));
    const r1 = document.querySelector("[data-entry-id='r1']") as HTMLElement;
    expect(r1.textContent).toContain(tsp("loc.ui.shop.buyback.price", { price: lingshi(2) }));
    expect(r1.textContent).toContain(tsp("loc.ui.shop.buyback.remaining", { time: tsp("loc.ui.shop.duration", { hours: 23, minutes: 5 }) }));
  });

  it("余额不足、背包满时回购按钮禁用并说明；到期的不能回购", () => {
    open({ initialTab: "buyback", buyback: { ...BUYBACK, entries: [...BUYBACK.entries, entry("r4", { name: "过期剑", expiresAtMs: NOW })] } });
    const button = (id: string): HTMLElement => within(document.querySelector(`[data-entry-id='${id}']`) as HTMLElement).getByRole("button", { name: tsp("loc.ui.shop.buyback.button") });
    expect(button("r2").getAttribute("aria-disabled")).toBe("true");
    expect((document.querySelector("[data-entry-id='r2']") as HTMLElement).textContent).toContain(tsp("loc.ui.shop.buyback.block.balance"));
    expect(button("r3").getAttribute("aria-disabled")).toBe("true");
    expect((document.querySelector("[data-entry-id='r3']") as HTMLElement).textContent).toContain(tsp("loc.ui.shop.buyback.block.capacity"));
    expect(button("r4").getAttribute("aria-disabled")).toBe("true");
    expect((document.querySelector("[data-entry-id='r4']") as HTMLElement).textContent).toContain(tsp("loc.ui.shop.buyback.expired"));
  });

  it("回购走确认框，确认后只报告回购意图", () => {
    const p = open({ initialTab: "buyback" });
    fireEvent.click(within(document.querySelector("[data-entry-id='r1']") as HTMLElement).getByRole("button", { name: tsp("loc.ui.shop.buyback.button") }));
    const d = screen.getByRole("dialog", { name: tsp("loc.ui.shop.buyback.confirm.title") });
    fireEvent.click(within(d).getByRole("button", { name: tsp("loc.ui.shop.buyback.confirm.ok") }));
    expect(p.onBuyback).toHaveBeenCalledWith("r1", expect.any(String));
  });

  it("列表将满时提示；首次空说明用途", () => {
    open({ initialTab: "buyback", buyback: { ...BUYBACK, usage: { used: 28, capacity: 30, nearFull: true } } });
    expect(screen.getByTestId("shop-buyback-near-full").textContent).toBe(tsp("loc.ui.shop.buyback.near_full", { used: 28, capacity: 30 }));
    cleanup();
    open({ initialTab: "buyback", buyback: { ...BUYBACK, entries: [], usage: { used: 0, capacity: 30, nearFull: false } } });
    expect(screen.getByTestId("shop-first-empty").textContent).toBe(tsp("loc.ui.shop.first_empty.buyback"));
  });

  it("视图还没到的标签页显示加载中", () => {
    open({ initialTab: "buyback", buyback: null });
    expect(screen.getByRole("status")).toBeTruthy();
  });
});

describe("出售页：不收购的行与没有可卖物品（总指挥 2026-12-25）", () => {
  it("不收购的物品：没有复选框、不写价格，只计入末尾“n 件不可出售”（次要灰色）", () => {
    open({ sell: { ...SELL, items: [...SELL.items, sellItem("s6", { name: "herb", block: "not_accepted", price: 0n })] } });
    expect(screen.queryByRole("checkbox", { name: "hp-powder" })).toBeNull();
    const fold = screen.getByTestId("shop-sell-unsellable");
    expect(fold.textContent).toBe(tsp("loc.ui.shop.sell.unsellable", { count: 2 }));
    expect(fold.getAttribute("data-tone")).toBe("muted");
  });
  // 巡检 2026-12-29（总指挥裁定 5）：三个按钮都灰看起来像整页坏了；只有“出售已选”禁用，另外两个保持正常。
  it("没有可出售的物品：只有“出售已选”禁用，提示“暂无可出售的装备”；重选与全不选保持正常", () => {
    open({ sell: { ...SELL, items: [sellItem("s5", { name: "hp-powder", block: "not_accepted", price: 0n })] } });
    expect(screen.getByRole("button", { name: tsp("loc.ui.shop.sell.button") }).getAttribute("aria-disabled")).toBe("true");
    for (const key of ["loc.ui.shop.sell.reset", "loc.ui.shop.sell.clear"] as const) {
      expect(screen.getByRole("button", { name: tsp(key) }).getAttribute("aria-disabled")).toBe("false");
    }
    expect(screen.getByText(tsp("loc.ui.shop.sell.nothing_sellable"))).toBeTruthy();
    expect(screen.queryByText(tsp("loc.ui.shop.sell.none_selected"))).toBeNull();
  });
});
