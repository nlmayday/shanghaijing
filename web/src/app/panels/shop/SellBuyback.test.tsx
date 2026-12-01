// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { tsp } from "../../../i18n/shop";
import { ShopWindow, type ShopWindowProps } from "./ShopWindow";
import { evictedCount } from "./shop-model";
import { BUY, BUYBACK, entry, NOW, SELL } from "./test-helpers";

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
const lingshi = (amount: number): string => tsp("loc.ui.shop.price", { currency: tsp("loc.ui.shop.currency.lingshi"), amount });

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
    expect(sellRow("s5").textContent).toContain(tsp("loc.ui.shop.sell.block.not_accepted"));
    expect(screen.getByTestId("shop-sell-count").textContent).toBe(tsp("loc.ui.shop.sell.selected", { count: 2 }));
    expect(sellRow("s2").textContent).toContain(tsp("loc.ui.shop.sell.price", { price: lingshi(2) }));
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
    const p = open();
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

  it("回购列表将满时提示；本次出售会超出上限时，确认框要求先确认“最早的 N 条回购记录将无法再回购”（ISS-181 裁决：先进先出挤掉）", () => {
    open({ sell: { ...SELL, buyback: { used: 29, capacity: 30, nearFull: true } } });
    expect(screen.getByTestId("shop-sell-near-full").textContent).toBe(tsp("loc.ui.shop.sell.near_full", { used: 29, capacity: 30 }));
    fireEvent.click(screen.getByRole("button", { name: tsp("loc.ui.shop.sell.button") }));
    const d = screen.getByRole("dialog", { name: tsp("loc.ui.shop.sell.confirm.title") });
    // 默认选中 2 件，29 + 2 超出 30 项上限 1 条：最早的 1 条被挤掉。
    expect(within(d).getByRole("checkbox", { name: tsp("loc.ui.shop.sell.overflow_ack", { count: 1 }) })).toBeTruthy();
  });

  it("挤掉的条数按服务端给的已用与上限算（出售后多出几条就挤掉几条），没超出时不要求勾选", () => {
    expect(evictedCount({ used: 29, capacity: 30, nearFull: true }, 2)).toBe(1);
    expect(evictedCount({ used: 30, capacity: 30, nearFull: true }, 3)).toBe(3);
    expect(evictedCount({ used: 3, capacity: 30, nearFull: false }, 2)).toBe(0);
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
