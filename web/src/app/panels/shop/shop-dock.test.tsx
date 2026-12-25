// @vitest-environment jsdom
// 窗口规格 7（总指挥 2026-12-16）：商店是独立窗口，背包作为另一扇窗口停靠在它右侧；右键背包里的物品出售，右键商店物品购买。
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { tsp } from "../../../i18n/shop";
import type { DockBagView } from "../dock/dock-grid";
import { ShopWindow, type ShopWindowProps } from "./ShopWindow";
import { BUY, BUYBACK, NOW, offer, SELL, selection } from "./test-helpers";

afterEach(cleanup);

const BAG: DockBagView = {
  capacity: { used: 2, total: 70, sources: [{ kind: "base", slots: 70 }] },
  items: [
    { instanceId: "s1", name: "iron-sword", quality: "fan", category: "equipment", count: 1, bound: false, locked: false },
    { instanceId: "s2", name: "bracer", quality: "ling", category: "equipment", count: 1, bound: false, locked: false },
    { instanceId: "s5", name: "hp-powder", quality: "fan", category: "consumable", count: 3, bound: false, locked: false },
  ],
};

const props = (over: Partial<ShopWindowProps> = {}): ShopWindowProps => ({
  phase: "ready",
  initialTab: "buy",
  buy: BUY,
  sell: SELL,
  buyback: BUYBACK,
  bag: BAG,
  nowMs: NOW,
  submit: { state: "idle" },
  closedReason: null,
  inline: false,
  initial: { x: 100, y: 120 },
  onClose: vi.fn(),
  onBuy: vi.fn(),
  onUndo: vi.fn(),
  onSell: vi.fn(),
  onBuyback: vi.fn(),
  onSelectionChange: vi.fn(),
  ...over,
});

const shopWin = (): HTMLElement => screen.getByRole("dialog", { name: tsp("loc.ui.shop.title") });
const bagWin = (): HTMLElement => screen.getByRole("dialog", { name: tsp("loc.ui.shop.bag_title") });
const bagSlot = (name: RegExp): HTMLElement => within(screen.getByTestId("shop-grid-bag")).getByRole("button", { name });

describe("商店与停靠的背包（窗口规格 7）", () => {
  it("两扇窗口：背包停靠在商店右侧、同一高度；没给背包视图时不画背包；页签是窗口小页签，说明在“?”里", () => {
    render(<ShopWindow {...props()} />);
    expect(shopWin().querySelector(".ui-tabs[data-variant='window']")).not.toBeNull();
    expect(within(shopWin()).getByRole("button", { name: /说明/u })).toBeTruthy();
    expect(Number(bagWin().dataset["x"])).toBeGreaterThan(Number(shopWin().dataset["x"]));
    expect(bagWin().dataset["y"]).toBe(shopWin().dataset["y"]);
    expect(within(bagWin()).getByTestId("shop-grid-bag").querySelectorAll(".ui-slot")).toHaveLength(70);
    cleanup();
    render(<ShopWindow {...props({ bag: null })} />);
    expect(screen.queryByRole("dialog", { name: tsp("loc.ui.shop.bag_title") })).toBeNull();
  });

  it("右键背包里的物品：切到出售页、只选这一件；服务端预览到了弹出售确认，确认后只报告这一件", () => {
    const p = props();
    const r = render(<ShopWindow {...p} />);
    fireEvent.contextMenu(bagSlot(/iron-sword/u));
    expect(within(shopWin()).getByRole("tab", { name: tsp("loc.ui.shop.tab.sell") }).getAttribute("aria-selected")).toBe("true");
    expect(p.onSelectionChange).toHaveBeenLastCalledWith(["s1"]);
    r.rerender(<ShopWindow {...p} sell={{ ...SELL, selection: selection(["s1"]) }} />);
    const d = screen.getByRole("dialog", { name: tsp("loc.ui.shop.sell.confirm.title") });
    fireEvent.click(within(d).getByRole("button", { name: tsp("loc.ui.shop.sell.confirm.ok") }));
    expect(p.onSell).toHaveBeenCalledWith(["s1"], expect.any(String));
  });

  it("右键 NPC 不收的物品：就地说明原因，不选、不弹确认框", () => {
    const p = props();
    render(<ShopWindow {...p} />);
    fireEvent.contextMenu(bagSlot(/hp-powder/u));
    expect(screen.getByTestId("shop-sell-block").textContent).toBe(tsp("loc.ui.shop.sell.block.not_accepted"));
    expect(p.onSelectionChange).not.toHaveBeenCalledWith(["s5"]);
    expect(screen.queryByRole("dialog", { name: tsp("loc.ui.shop.sell.confirm.title") })).toBeNull();
  });

  it("右键商店物品：直接弹购买确认框（数量 1），确认后报告购买意图", () => {
    const p = props();
    render(<ShopWindow {...p} />);
    fireEvent.contextMenu(shopWin().querySelector("[data-offer-id='hp']") as HTMLElement);
    const d = screen.getByRole("dialog", { name: tsp("loc.ui.shop.confirm.title") });
    expect(d.querySelector("[data-fact='quantity']")?.textContent).toContain(tsp("loc.ui.shop.confirm.quantity", { n: 1 }));
    fireEvent.click(within(d).getByRole("button", { name: tsp("loc.ui.shop.confirm.ok") }));
    expect(p.onBuy).toHaveBeenCalledWith("hp", 1, expect.any(String));
  });

  it("右键现在买不了的商品（上限为 0）：不弹确认框，选中它让右侧详情说明原因", () => {
    render(<ShopWindow {...props({ buy: { ...BUY, offers: [offer("full", { maxQuantity: 0, maxReason: "capacity" })] } })} />);
    fireEvent.contextMenu(shopWin().querySelector("[data-offer-id='full']") as HTMLElement);
    expect(screen.queryByRole("dialog", { name: tsp("loc.ui.shop.confirm.title") })).toBeNull();
    expect(shopWin().querySelector("[data-offer-id='full']")?.getAttribute("data-selected")).toBe("true");
  });

  it("批量出售（UI-BAG-002）：不在出售页时左键背包物品，切到出售页、只选这一件、不弹确认框；再左键别的加选，点已选的取消", () => {
    const p = props();
    render(<ShopWindow {...p} />);
    fireEvent.click(bagSlot(/iron-sword/u));
    expect(within(shopWin()).getByRole("tab", { name: tsp("loc.ui.shop.tab.sell") }).getAttribute("aria-selected")).toBe("true");
    expect(p.onSelectionChange).toHaveBeenLastCalledWith(["s1"]);
    expect(screen.queryByRole("dialog", { name: tsp("loc.ui.shop.sell.confirm.title") })).toBeNull();
    expect(bagSlot(/iron-sword/u).getAttribute("aria-pressed")).toBe("true");
    expect(bagSlot(/bracer/u).getAttribute("aria-pressed")).toBe("false");
    fireEvent.click(bagSlot(/bracer/u));
    expect(p.onSelectionChange).toHaveBeenLastCalledWith(["s1", "s2"]);
    fireEvent.click(bagSlot(/iron-sword/u));
    expect(p.onSelectionChange).toHaveBeenLastCalledWith(["s2"]);
    expect(bagSlot(/iron-sword/u).getAttribute("aria-pressed")).toBe("false");
  });

  it("批量出售：左键 NPC 不收的物品就地说明原因，已选的不变", () => {
    const p = props({ initialTab: "sell" });
    render(<ShopWindow {...p} />);
    fireEvent.click(bagSlot(/hp-powder/u));
    expect(screen.getByTestId("shop-sell-block").textContent).toBe(tsp("loc.ui.shop.sell.block.not_accepted"));
    expect(p.onSelectionChange).toHaveBeenLastCalledWith(["s1", "s2"]);
  });

  it("批量出售：在出售页时，背包里已勾选（将出售）的物品高亮", () => {
    render(<ShopWindow {...props({ initialTab: "sell" })} />);
    expect(bagSlot(/iron-sword/u).getAttribute("aria-pressed")).toBe("true");
    expect(bagSlot(/bracer/u).getAttribute("aria-pressed")).toBe("true");
    expect(bagSlot(/hp-powder/u).getAttribute("aria-pressed")).toBe("false");
  });

  it("只卖不收的商店（NPC 没有出售回购服务）：只有购买页；背包不能点选出售、右键不切页，说明写去别处出售", () => {
    const p = props({ tabs: ["buy"] });
    render(<ShopWindow {...p} />);
    expect(within(shopWin()).getAllByRole("tab").map((x) => x.textContent)).toEqual([tsp("loc.ui.shop.tab.buy")]);
    expect(bagSlot(/iron-sword/u).getAttribute("aria-pressed")).toBeNull();
    fireEvent.contextMenu(bagSlot(/iron-sword/u));
    fireEvent.click(bagSlot(/iron-sword/u));
    expect(within(shopWin()).getByRole("tab", { name: tsp("loc.ui.shop.tab.buy") }).getAttribute("aria-selected")).toBe("true");
    expect(p.onSelectionChange).not.toHaveBeenCalled();
    expect(screen.getByTestId("shop-bag-hint").textContent).toBe(tsp("loc.ui.shop.bag_hint_buy_only"));
  });
});
