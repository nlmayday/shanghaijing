// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { rid } from "../../../assets/manifest";
import { tw } from "../../../i18n/warehouse";
import { WarehouseWindow, type WarehouseWindowProps } from "./WarehouseWindow";
import type { WarehouseItem, WarehouseView } from "./warehouse-model";

afterEach(cleanup);

const item = (instanceId: string, over: Partial<WarehouseItem> = {}): WarehouseItem => ({
  instanceId,
  name: `物品${instanceId}`,
  quality: "fan",
  category: "material",
  count: 1,
  bound: false,
  locked: false,
  ...over,
});

const WH: WarehouseView = {
  capacity: { used: 2, total: 140, sources: [{ kind: "base", slots: 120 }, { kind: "realm", slots: 20 }], nextFreeExpandNode: 12 },
  items: [item("w1", { name: "青锋剑", category: "equipment", quality: "bao", iconId: rid("EQP_EQLQWPNQM_DEFAULT_ICON_V001") }), item("w2", { name: "回春丹", category: "consumable", count: 20 })],
};

const BAG: WarehouseView = {
  capacity: { used: 2, total: 70, sources: [{ kind: "base", slots: 60 }, { kind: "realm", slots: 10 }], nextFreeExpandNode: 9 },
  items: [item("b1", { name: "妖兽骨", count: 99 }), item("b2", { name: "本命剑", category: "equipment", bound: true, characterBound: true })],
};

const open = (over: Partial<WarehouseWindowProps> = {}) => {
  const props: WarehouseWindowProps = {
    kind: "character",
    phase: "ready",
    warehouse: WH,
    bag: BAG,
    conflict: false,
    closedReason: null,
    inline: true,
    initial: { x: 0, y: 0 },
    onClose: vi.fn(),
    onStore: vi.fn(),
    onTake: vi.fn(),
    onSort: vi.fn(),
    ...over,
  };
  render(<WarehouseWindow {...props} />);
  return props;
};

// 两种仓库都从仓库 NPC 打开（04_ux/02 §4.4 的入口同为“仓库NPC”）：一个窗口，标题“仓库”，标题栏下两个标签页切换。
const dialog = (): HTMLElement => screen.getByRole("dialog", { name: tw("loc.ui.wh.title.window") });

describe("仓库 UI-WH-001 / UI-WH-002 外壳（P2 界面骨架）", () => {
  it("角色仓库与账号仓库同一组件：Screen ID 随标签页不同", () => {
    open();
    expect(dialog().querySelector("[data-screen='UI-WH-001']")).not.toBeNull();
    cleanup();
    open({ kind: "account" });
    expect(dialog().querySelector("[data-screen='UI-WH-002']")).not.toBeNull();
  });

  it("标题栏下有“角色仓库 / 账号仓库”标签页：当前页选中，点另一页报告切换（由调用方取对应视图）", () => {
    const onKindChange = vi.fn();
    open({ onKindChange });
    // 第一组标签页是仓库种类（里面还有仓库侧的品类标签页）。
    const kindList = screen.getByTestId("wh-kind-tabs").querySelector("[role='tablist']") as HTMLElement;
    const tabs = within(kindList).getAllByRole("tab");
    expect(tabs.map((t) => t.textContent)).toEqual([tw("loc.ui.wh.title.character"), tw("loc.ui.wh.title.account")]);
    expect(tabs[0]?.getAttribute("aria-selected")).toBe("true");
    fireEvent.click(tabs[1] as HTMLElement);
    expect(onKindChange).toHaveBeenCalledWith("account");
  });

  it("仓库在左、背包在右，各是一块格子区；仓库格数等于总容量", () => {
    open();
    const wh = screen.getByTestId("wh-grid-warehouse");
    const bag = screen.getByTestId("wh-grid-bag");
    expect(wh.querySelectorAll(".ui-slot")).toHaveLength(140);
    expect(wh.querySelectorAll(".ui-slot[data-state='ready']")).toHaveLength(2);
    expect(bag.querySelectorAll(".ui-slot")).toHaveLength(70);
    expect(within(wh).getByRole("img", { name: "青锋剑" })).toBeTruthy();
  });

  it("容量显示已用/总数与来源拆分，数值只取传入的服务端视图", () => {
    open();
    const cap = screen.getByTestId("wh-capacity");
    expect(cap.textContent).toContain(tw("loc.ui.wh.capacity", { used: 2, total: 140 }));
    expect(cap.textContent).toContain(tw("loc.ui.wh.source.base", { slots: 120 }));
    expect(cap.textContent).toContain(tw("loc.ui.wh.source.realm", { slots: 20 }));
    // “成就不提供仓库容量”是设计口径，玩家看不懂，不显示（总指挥 2026-12-14）。
    expect(cap.textContent).not.toContain("成就");
  });

  it("点背包物品报告“存入”意图，点仓库物品报告“取出”意图；整理报告意图；物品位置不在本地改动", () => {
    const p = open();
    fireEvent.click(within(screen.getByTestId("wh-grid-bag")).getByRole("button", { name: /妖兽骨/u }));
    expect(p.onStore).toHaveBeenCalledWith("b1");
    fireEvent.click(within(screen.getByTestId("wh-grid-warehouse")).getByRole("button", { name: /回春丹/u }));
    expect(p.onTake).toHaveBeenCalledWith("w2");
    fireEvent.click(screen.getByRole("button", { name: tw("loc.ui.wh.sort") }));
    expect(p.onSort).toHaveBeenCalledTimes(1);
    expect(screen.getByTestId("wh-grid-warehouse").querySelectorAll(".ui-slot[data-state='ready']")).toHaveLength(2);
    expect(screen.getByTestId("wh-grid-bag").querySelectorAll(".ui-slot[data-state='ready']")).toHaveLength(2);
  });

  it("账号仓库：背包里的角色绑定物显示为禁用并说明原因，点了不发存入", () => {
    const p = open({ kind: "account" });
    const bag = screen.getByTestId("wh-grid-bag");
    const blocked = bag.querySelector(".ui-slot[data-state='disabled']") as HTMLElement;
    expect(blocked.getAttribute("title")).toBe(tw("loc.ui.wh.character_bound"));
    fireEvent.click(blocked);
    expect(p.onStore).not.toHaveBeenCalled();
    expect(screen.getByTestId("wh-bound-note").textContent).toContain(tw("loc.ui.wh.character_bound"));
  });

  it("角色仓库：角色绑定物可以存入", () => {
    const p = open();
    fireEvent.click(within(screen.getByTestId("wh-grid-bag")).getByRole("button", { name: /本命剑/u }));
    expect(p.onStore).toHaveBeenCalledWith("b2");
    expect(screen.queryByTestId("wh-bound-note")).toBeNull();
  });

  it("仓库侧按品类筛选；筛选为空时显示当前筛选，一键清除后恢复", () => {
    open();
    fireEvent.click(screen.getByRole("tab", { name: tw("loc.ui.wh.category.equipment") }));
    expect(screen.getByTestId("wh-grid-warehouse").querySelectorAll(".ui-slot")).toHaveLength(1);
    fireEvent.change(screen.getByLabelText(tw("loc.ui.wh.search")), { target: { value: "不存在" } });
    const empty = screen.getByTestId("wh-filter-empty");
    expect(empty.textContent).toContain("不存在");
    fireEvent.click(within(empty).getByRole("button", { name: tw("loc.ui.wh.clear_filter") }));
    expect(screen.getByTestId("wh-grid-warehouse").querySelectorAll(".ui-slot")).toHaveLength(140);
  });

  it("版本冲突：格子区上方提示“物品状态已变化”，说明已刷新、物品没有变化", () => {
    open({ conflict: true });
    const banner = screen.getByTestId("wh-conflict");
    expect(banner.textContent).toBe(tw("loc.ui.wh.conflict"));
    expect(banner.textContent).toContain("物品状态已变化");
    expect(banner.textContent).toContain("已刷新");
    expect(banner.textContent).toContain("物品没有变化");
  });

  it("首次空：仓库没有物品时说明用途（角色仓库与账号仓库各一句）", () => {
    open({ warehouse: { ...WH, items: [] } });
    expect(screen.getByTestId("wh-first-empty").textContent).toBe(tw("loc.ui.wh.first_empty.character"));
    cleanup();
    open({ kind: "account", warehouse: { ...WH, items: [] } });
    expect(screen.getByTestId("wh-first-empty").textContent).toBe(tw("loc.ui.wh.first_empty.account"));
  });

  it("进入战斗或离开 NPC 距离：页面显示为禁用并说明原因（04_ux/02 §3）", () => {
    open({ closedReason: "combat" });
    expect(dialog().textContent).toContain(tw("loc.ui.wh.closed.combat"));
    expect(screen.queryByTestId("wh-grid-bag")).toBeNull();
    cleanup();
    open({ closedReason: "distance" });
    expect(dialog().textContent).toContain(tw("loc.ui.wh.closed.distance"));
  });

  it("加载、错误、禁用三种状态", () => {
    open({ phase: "loading", warehouse: null });
    expect(screen.queryByTestId("wh-grid-warehouse")).toBeNull();
    cleanup();
    open({ phase: "error", errorText: "取不到" });
    expect(dialog().textContent).toContain("取不到");
    cleanup();
    open({ phase: "disabled", disabledReason: "迁移中" });
    expect(dialog().textContent).toContain("迁移中");
  });
});

// 后端还没建仓库时（P2-B04：没建的容器以容量 0、空 ID 列出）：仓库一侧显示空状态，不画 0 个格子。
describe("容量 0 的仓库", () => {
  it("显示“尚未开放”空状态，整理按钮不出现", () => {
    open({ warehouse: { capacity: { used: 0, total: 0, sources: [] }, items: [] } });
    expect(screen.getByTestId("wh-unavailable").textContent).toBe(tw("loc.ui.wh.unavailable"));
    expect(screen.queryByRole("button", { name: tw("loc.ui.wh.sort") })).toBeNull();
  });
});

describe("仓库物品图标占位（总指挥 2026-12-14）", () => {
  it("每件物品都有类别字兜底；有 iconId 的另画图标", () => {
    open();
    const glyphs = [...dialog().querySelectorAll("[data-placeholder]")].map((g) => g.textContent).sort();
    expect(glyphs).toEqual(["材", "药", "装", "装"].sort());
    expect(dialog().querySelectorAll(".ui-icon").length).toBeGreaterThan(0);
  });
});
