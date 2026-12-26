// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { rid } from "../../../assets/manifest";
import { tb } from "../../../i18n/bag";
import { realmNodeLabel } from "../../../i18n/realm";
import { tw } from "../../../i18n/warehouse";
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

/** 悬停容量，等提示出来，返回提示文字。 */
function capacityTip(): string {
  vi.useFakeTimers();
  fireEvent.pointerEnter(screen.getByTestId("bag-capacity").parentElement as HTMLElement);
  act(() => void vi.advanceTimersByTime(5_000));
  const text = screen.getByRole("tooltip").textContent ?? "";
  vi.useRealTimers();
  return text;
}

const toolbar = (): HTMLElement => within(root()).getByRole("toolbar");

describe("背包 UI-BAG-001（窗口规格）", () => {
  it("标明 Screen ID；工具条左边容量写成“3/70”，来源明细与下一次免费扩容在悬停提示里", () => {
    open();
    expect(root().querySelector("[data-screen='UI-BAG-001']")).not.toBeNull();
    expect(screen.getByTestId("bag-capacity").textContent).toBe(tw("loc.ui.wh.capacity_short", { used: 3, total: 70 }));
    const tip = capacityTip();
    expect(tip).toContain(tw("loc.ui.wh.source.base", { slots: 60 }));
    expect(tip).toContain(tw("loc.ui.wh.source.realm", { slots: 10 }));
    expect(tip).toContain(realmNodeLabel(9));
    expect(tip).not.toContain("成就");
  });

  it("一行工具条：分类筛选（不是页签）、搜索图标按下才展开输入框；说明收进标题旁的“?”", () => {
    open();
    expect(root().querySelector("[role='tab']")).toBeNull();
    expect(within(toolbar()).getByRole("radiogroup")).toBeTruthy();
    expect(within(toolbar()).queryByRole("searchbox")).toBeNull();
    fireEvent.click(within(toolbar()).getByRole("button", { name: tw("loc.ui.wh.search") }));
    expect(within(toolbar()).getByRole("searchbox")).toBeTruthy();
    expect(within(root()).getByRole("button", { name: /说明/u })).toBeTruthy();
  });

  it("单击只选中（高亮），不另开详情区；看详情靠悬停提示（总指挥 2026-12-16）", () => {
    open();
    fireEvent.click(within(screen.getByTestId("bag-grid")).getByRole("button", { name: /回春丹/u }));
    expect(screen.getByTestId("bag-grid").querySelectorAll("[data-selected]")).toHaveLength(1);
    expect(screen.queryByTestId("bag-detail")).toBeNull();
  });

  it("格子区 10 列 × 7 行可见（列数整除各档容量，总指挥 2026-12-26），窗口宽度按列数算死", () => {
    open();
    const grid = screen.getByTestId("bag-grid").querySelector(".ui-slot-grid") as HTMLElement;
    expect(grid.style.getPropertyValue("--grid-cols")).toBe("10");
    expect(grid.style.getPropertyValue("--grid-rows")).toBe("7");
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
    fireEvent.click(within(toolbar()).getByRole("radio", { name: tw("loc.ui.wh.category.equipment") }));
    const grid = screen.getByTestId("bag-grid");
    expect(grid.querySelectorAll(".ui-slot")).toHaveLength(1);
    expect(within(grid).getByRole("button", { name: /青锋剑/u })).toBeTruthy();
  });

  it("筛选为空时显示当前筛选，一键清除后恢复全部", () => {
    open();
    fireEvent.click(within(toolbar()).getByRole("button", { name: tw("loc.ui.wh.search") }));
    fireEvent.change(within(toolbar()).getByRole("searchbox"), { target: { value: "不存在" } });
    const empty = screen.getByTestId("bag-filter-empty");
    expect(empty.textContent).toContain("不存在");
    fireEvent.click(within(empty).getByRole("button", { name: tb("loc.ui.bag.clear_filter") }));
    expect(screen.queryByTestId("bag-filter-empty")).toBeNull();
    expect(screen.getByTestId("bag-grid").querySelectorAll(".ui-slot")).toHaveLength(70);
  });

  // ISS-357 总指挥裁定（2026-12-27）：“等级”按穿戴所需境界节点，选项显示成境界名；快捷开关“只看能穿的”按当前节点。
  it("按等级（境界名）筛选；只看能穿的按当前节点；为空时写出这两项，清除后复位", () => {
    const bag: BagView = { ...BAG, items: [...BAG.items, item("w2", { name: "铁剑", category: "equipment", requiredNode: 2 }), item("w9", { name: "玄剑", category: "equipment", requiredNode: 9 })] };
    open({ bag, selfNode: 4 });
    const grid = (): HTMLElement => screen.getByTestId("bag-grid");
    const level = screen.getByRole("combobox", { name: tb("loc.ui.bag.filter.level") });
    expect([...level.querySelectorAll("option")].map((o) => [o.value, o.textContent])).toEqual([
      ["all", tb("loc.ui.bag.filter.level_all")],
      ["2", realmNodeLabel(2)],
      ["9", realmNodeLabel(9)],
    ]);
    fireEvent.change(level, { target: { value: "9" } });
    expect(within(grid()).getByRole("button", { name: /玄剑/u })).toBeTruthy();
    expect(grid().querySelectorAll(".ui-slot")).toHaveLength(1);
    fireEvent.change(level, { target: { value: "all" } });
    const wearable = screen.getByRole("checkbox", { name: tb("loc.ui.bag.filter.wearable") });
    fireEvent.click(wearable);
    expect(grid().querySelectorAll(".ui-slot")).toHaveLength(1);
    expect(within(grid()).getByRole("button", { name: /铁剑/u })).toBeTruthy();
    fireEvent.change(level, { target: { value: "9" } });
    const empty = screen.getByTestId("bag-filter-empty");
    expect(empty.textContent).toContain(realmNodeLabel(9));
    expect(empty.textContent).toContain(tb("loc.ui.bag.filter.wearable"));
    fireEvent.click(within(empty).getByRole("button", { name: tb("loc.ui.bag.clear_filter") }));
    expect(grid().querySelectorAll(".ui-slot")).toHaveLength(70);
    expect(screen.getByRole("checkbox", { name: tb("loc.ui.bag.filter.wearable") }).getAttribute("aria-checked")).toBe("false");
  });

  // P2-C03：工具条下一行按品阶、阶数、绑定筛选；阶数选项取背包里实际有的阶。
  it("按品阶、阶数、绑定筛选；为空时写出全部当前筛选，清除后三项一起复位", () => {
    const bag: BagView = { ...BAG, items: [...BAG.items, item("4", { name: "妖骨", tier: 2, bound: true })] };
    open({ bag });
    const grid = (): HTMLElement => screen.getByTestId("bag-grid");
    fireEvent.change(screen.getByRole("combobox", { name: tb("loc.ui.bag.filter.quality") }), { target: { value: "bao" } });
    expect(grid().querySelectorAll(".ui-slot")).toHaveLength(1);
    expect(within(grid()).getByRole("button", { name: /青锋剑/u })).toBeTruthy();
    fireEvent.change(screen.getByRole("combobox", { name: tb("loc.ui.bag.filter.quality") }), { target: { value: "all" } });
    const tier = screen.getByRole("combobox", { name: tb("loc.ui.bag.filter.tier") });
    expect([...tier.querySelectorAll("option")].map((o) => o.value)).toEqual(["all", "2"]);
    fireEvent.change(tier, { target: { value: "2" } });
    expect(within(grid()).getByRole("button", { name: /妖骨/u })).toBeTruthy();
    fireEvent.change(screen.getByRole("combobox", { name: tb("loc.ui.bag.filter.bound") }), { target: { value: "unbound" } });
    const empty = screen.getByTestId("bag-filter-empty");
    expect(empty.textContent).toContain(tb("loc.ui.bag.filter.tier_n", { tier: 2 }));
    expect(empty.textContent).toContain(tb("loc.ui.bag.filter.bound.unbound"));
    fireEvent.click(within(empty).getByRole("button", { name: tb("loc.ui.bag.clear_filter") }));
    expect(grid().querySelectorAll(".ui-slot")).toHaveLength(70);
    expect((screen.getByRole("combobox", { name: tb("loc.ui.bag.filter.tier") }) as HTMLSelectElement).value).toBe("all");
  });

  it("悬停装备报 onItemHover（世界层据此向服务端取对比，P2-C04）；悬停材料不报", () => {
    const onItemHover = vi.fn();
    open({ onItemHover });
    fireEvent.pointerEnter(within(screen.getByTestId("bag-grid")).getByRole("button", { name: /青锋剑/u }));
    fireEvent.pointerEnter(within(screen.getByTestId("bag-grid")).getByRole("button", { name: /物品3/u }));
    expect(onItemHover).toHaveBeenCalledTimes(1);
    expect(onItemHover).toHaveBeenCalledWith("1");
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

  it("出售要在商店 NPC 处（P2-C03）：没有可出售的商店时“去出售”禁用并写原因，点了不回调", () => {
    const onGoSell = vi.fn();
    open({ bag: { ...BAG, capacity: { ...BAG.capacity, used: 70 } }, onGoSell, goSellBlocked: true });
    const full = screen.getByTestId("bag-full");
    const button = within(full).getByRole("button", { name: tb("loc.ui.bag.go_sell") });
    expect(button.getAttribute("aria-disabled")).toBe("true");
    expect(within(full).getByText(tb("loc.ui.bag.go_sell_npc"))).toBeTruthy();
    fireEvent.click(button);
    expect(onGoSell).not.toHaveBeenCalled();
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

describe("背包货币栏（界面盘点 2026-12-25：成熟网游背包底部必有货币栏）", () => {
  it("给了灵石余额时底部显示“灵石 1,234”", () => {
    open({ lingshi: 1234n });
    expect(screen.getByTestId("bag-wallet").textContent).toBe(tb("loc.ui.bag.wallet.lingshi", { amount: "1,234" }));
  });
  it("没给余额时不显示货币栏", () => {
    open();
    expect(screen.queryByTestId("bag-wallet")).toBeNull();
  });
});
