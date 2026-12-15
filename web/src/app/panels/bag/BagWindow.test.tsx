// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { rid } from "../../../assets/manifest";
import { tb } from "../../../i18n/bag";
import { BagWindow, type BagWindowProps } from "./BagWindow";
import type { BagItem, BagView } from "./bag-model";

afterEach(cleanup);

const item = (instanceId: string, over: Partial<BagItem> = {}): BagItem => ({
  instanceId,
  name: `物品${instanceId}`,
  quality: "fan",
  category: "material",
  count: 1,
  bound: false,
  locked: false,
  ...over,
});

const BAG: BagView = {
  capacity: { used: 3, total: 70, sources: [{ kind: "base", slots: 60 }, { kind: "realm", slots: 10 }], nextFreeExpandNode: 9 },
  items: [item("1", { name: "青锋剑", category: "equipment", quality: "bao" }), item("2", { name: "回春丹", category: "consumable", count: 12 }), item("3", { locked: true })],
};

const open = (over: Partial<BagWindowProps> = {}) =>
  render(<BagWindow phase="ready" bag={BAG} inline initial={{ x: 0, y: 0 }} onClose={vi.fn()} onGoWarehouse={vi.fn()} onGoSell={vi.fn()} {...over} />);

const root = (): HTMLElement => screen.getByRole("dialog", { name: tb("loc.ui.bag.title") });

describe("背包 UI-BAG-001 外壳（P2 界面骨架）", () => {
  it("标明 Screen ID；容量显示已用/总数与来源拆分，以及下一次免费扩容的节点", () => {
    open();
    expect(root().querySelector("[data-screen='UI-BAG-001']")).not.toBeNull();
    const cap = screen.getByTestId("bag-capacity");
    expect(cap.textContent).toContain(tb("loc.ui.bag.capacity", { used: 3, total: 70 }));
    expect(cap.textContent).toContain(tb("loc.ui.bag.source.base", { slots: 60 }));
    expect(cap.textContent).toContain(tb("loc.ui.bag.source.realm", { slots: 10 }));
    expect(screen.getByTestId("bag-next-expand").textContent).not.toBe("");
    // “成就不提供背包容量”是设计口径，玩家看不懂，正文与悬停提示都不显示（总指挥 2026-12-14）。
    expect(cap.textContent).not.toContain("成就");
    expect(cap.title).not.toContain("成就");
  });

  it("容量行放不下时省略：悬停提示里有整行全文（含下次扩容）与成就说明（总指挥 2026-12-08）", () => {
    open();
    const cap = screen.getByTestId("bag-capacity");
    const expand = screen.getByTestId("bag-next-expand").textContent ?? "";
    expect(cap.title).toContain(tb("loc.ui.bag.capacity", { used: 3, total: 70 }));
    expect(cap.title).toContain(expand.replace(/^·\s*/u, ""));
  });

  it("搜索框与品类页签在同一行（标签栏里）", () => {
    open();
    const bar = root().querySelector(".ui-tabs__list");
    expect(bar?.querySelector("input")).not.toBeNull();
  });

  it("格子数等于总容量：物品按服务端位置排在前面，其余是空格", () => {
    open();
    const grid = screen.getByTestId("bag-grid");
    expect(grid.querySelectorAll(".ui-slot")).toHaveLength(70);
    expect(grid.querySelectorAll(".ui-slot[data-state='ready']")).toHaveLength(3);
    expect(grid.querySelectorAll("[data-badge='locked']")).toHaveLength(1);
  });

  it("物品格按资源 ID 显示物品图标（不是空框），图标的无障碍名是物品名", () => {
    open({ bag: { ...BAG, items: [item("1", { name: "青锋剑", iconId: rid("EQP_EQLQWPNQM_DEFAULT_ICON_V001") })] } });
    const icon = within(screen.getByTestId("bag-grid")).getByRole("img", { name: "青锋剑" });
    expect(icon.closest(".ui-slot")).not.toBeNull();
  });

  it("按品类筛选只显示该品类；筛选中不画空格", () => {
    open();
    fireEvent.click(screen.getByRole("tab", { name: tb("loc.ui.bag.category.equipment") }));
    const grid = screen.getByTestId("bag-grid");
    expect(grid.querySelectorAll(".ui-slot")).toHaveLength(1);
    expect(within(grid).getByRole("button", { name: /青锋剑/u })).toBeTruthy();
  });

  it("筛选为空时显示当前筛选，一键清除后恢复全部", () => {
    open();
    fireEvent.change(screen.getByLabelText(tb("loc.ui.bag.search")), { target: { value: "不存在" } });
    const empty = screen.getByTestId("bag-filter-empty");
    expect(empty.textContent).toContain("不存在");
    fireEvent.click(within(empty).getByRole("button", { name: tb("loc.ui.bag.clear_filter") }));
    expect(screen.queryByTestId("bag-filter-empty")).toBeNull();
    expect(screen.getByTestId("bag-grid").querySelectorAll(".ui-slot")).toHaveLength(70);
  });

  it("背包满时提示，并给出“去仓库”“去出售”两个下一步", () => {
    const onGoWarehouse = vi.fn();
    const onGoSell = vi.fn();
    open({ bag: { ...BAG, capacity: { ...BAG.capacity, used: 70 } }, onGoWarehouse, onGoSell });
    const full = screen.getByTestId("bag-full");
    fireEvent.click(within(full).getByRole("button", { name: tb("loc.ui.bag.go_warehouse") }));
    fireEvent.click(within(full).getByRole("button", { name: tb("loc.ui.bag.go_sell") }));
    expect(onGoWarehouse).toHaveBeenCalledOnce();
    expect(onGoSell).toHaveBeenCalledOnce();
  });

  it("仓库只能在 NPC 处打开（P2-C14）：没有从 NPC 打开的仓库时“去仓库”禁用并写原因，点了不回调", () => {
    const onGoWarehouse = vi.fn();
    open({ bag: { ...BAG, capacity: { ...BAG.capacity, used: 70 } }, onGoWarehouse, goWarehouseBlocked: true });
    const full = screen.getByTestId("bag-full");
    const button = within(full).getByRole("button", { name: tb("loc.ui.bag.go_warehouse") });
    expect(button.getAttribute("aria-disabled")).toBe("true");
    expect(within(full).getByText(tb("loc.ui.bag.go_warehouse_npc"))).toBeTruthy();
    fireEvent.click(button);
    expect(onGoWarehouse).not.toHaveBeenCalled();
  });

  it("首次空：说明用途与获得途径，仍显示容量", () => {
    open({ bag: { ...BAG, capacity: { ...BAG.capacity, used: 0 }, items: [] } });
    expect(screen.getByTestId("bag-first-empty").textContent).toContain(tb("loc.ui.bag.first_empty"));
    expect(screen.getByTestId("bag-capacity")).toBeTruthy();
  });

  it("加载、错误、禁用三种状态走窗口的状态区，不显示假数据", () => {
    open({ phase: "loading", bag: null });
    expect(root().querySelector(".ui-panel")?.getAttribute("data-state")).toBe("loading");
    expect(screen.queryByTestId("bag-grid")).toBeNull();
    cleanup();
    open({ phase: "error", bag: null, errorText: "x" });
    expect(screen.getByRole("alert").textContent).toContain("x");
    cleanup();
    open({ phase: "disabled", bag: BAG, disabledReason: "y" });
    expect(root().querySelector(".ui-panel")?.getAttribute("data-state")).toBe("disabled");
    expect(root().textContent).toContain("y");
  });
});

// 后端还没建背包时（P2-B04：没建的容器以容量 0、空 ID 列出）：显示空状态，不画 0 个格子，也不报“背包已满”。
describe("容量 0 的背包", () => {
  it("显示“尚未开放”空状态，没有格子区与已满提示", () => {
    open({ bag: { capacity: { used: 0, total: 0, sources: [] }, items: [] } });
    expect(screen.getByTestId("bag-unavailable").textContent).toBe(tb("loc.ui.bag.unavailable"));
    expect(screen.queryByTestId("bag-grid")).toBeNull();
    expect(screen.queryByTestId("bag-full")).toBeNull();
    expect(screen.queryByTestId("bag-capacity")).toBeNull();
  });
});

describe("背包物品图标占位（总指挥 2026-12-14）", () => {
  // 有 iconId 的格画图标，图就绪前（测试里不加载图）仍以占位字兜底。
  it("没有 iconId 的材料画“材”字；有 iconId 的画图标，图未就绪时也是类别字", () => {
    open({ bag: { ...BAG, items: [item("1", { name: "妖兽骨", category: "material" }), item("2", { name: "回春丹", category: "consumable", iconId: rid("EQP_EQLQWPNQM_DEFAULT_ICON_V001") })] } });
    const grid = screen.getByTestId("bag-grid");
    expect([...grid.querySelectorAll("[data-placeholder]")].map((g) => g.textContent)).toEqual(["材", "药"]);
    expect(grid.querySelectorAll(".ui-icon")).toHaveLength(1);
  });
});
