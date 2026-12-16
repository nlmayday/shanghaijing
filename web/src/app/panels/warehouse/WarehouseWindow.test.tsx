// @vitest-environment jsdom
import { act, cleanup, createEvent, fireEvent, render, screen, within } from "@testing-library/react";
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

// 窗口规格 7（总指挥 2026-12-15/16）：仓库是独立窗口，背包作为另一扇窗口停靠在它右侧；右键或双击存取，也可拖动。
const dialog = (): HTMLElement => screen.getByRole("dialog", { name: tw("loc.ui.wh.title.window") });
const bagDialog = (): HTMLElement => screen.getByRole("dialog", { name: tw("loc.ui.wh.side.bag") });
const slotOf = (grid: string, name: RegExp): HTMLElement => within(screen.getByTestId(grid)).getByRole("button", { name });

/** HTML5 拖放：在 from 上开始拖，在 to 上放下（jsdom 没有 DataTransfer，用一个最小替身）。 */
function dragTo(from: HTMLElement, to: HTMLElement): void {
  const data = new Map<string, string>();
  const dataTransfer = { setData: (k: string, v: string) => void data.set(k, v), getData: (k: string) => data.get(k) ?? "", types: [] as string[], effectAllowed: "", dropEffect: "" };
  fireEvent.dragStart(from, { dataTransfer });
  fireEvent.dragOver(to, { dataTransfer });
  fireEvent.drop(to, { dataTransfer });
}

describe("仓库 UI-WH-001 / UI-WH-002（窗口规格）", () => {
  it("角色仓库与账号仓库同一组件：Screen ID 随标签页不同", () => {
    open();
    expect(dialog().querySelector("[data-screen='UI-WH-001']")).not.toBeNull();
    cleanup();
    open({ kind: "account" });
    expect(dialog().querySelector("[data-screen='UI-WH-002']")).not.toBeNull();
  });

  it("“角色仓库 / 账号仓库”是窗口小页签：当前页选中，点另一页报告切换", () => {
    const onKindChange = vi.fn();
    open({ onKindChange });
    const kinds = screen.getByTestId("wh-kind-tabs");
    expect(kinds.querySelector(".ui-tabs[data-variant='window']")).not.toBeNull();
    const tabs = within(kinds.querySelector("[role='tablist']") as HTMLElement).getAllByRole("tab");
    expect(tabs.map((t) => t.textContent)).toEqual([tw("loc.ui.wh.title.character"), tw("loc.ui.wh.title.account")]);
    fireEvent.click(tabs[1] as HTMLElement);
    expect(onKindChange).toHaveBeenCalledWith("account");
  });

  it("仓库与背包是两扇窗口：背包停靠在仓库右侧，仓库窗口里不再画背包；仓库格数等于总容量", () => {
    open({ inline: false, initial: { x: 100, y: 120 } });
    expect(within(dialog()).queryByTestId("wh-grid-bag")).toBeNull();
    expect(within(bagDialog()).getByTestId("wh-grid-bag").querySelectorAll(".ui-slot")).toHaveLength(70);
    expect(Number(bagDialog().dataset["x"])).toBeGreaterThan(100);
    expect(bagDialog().dataset["y"]).toBe("120");
    const wh = screen.getByTestId("wh-grid-warehouse");
    expect(wh.querySelectorAll(".ui-slot")).toHaveLength(140);
    expect(within(wh).getByRole("img", { name: "青锋剑" })).toBeTruthy();
  });

  it("工具条左边写容量“2/140”，来源明细与下一次扩容在悬停提示里；说明收进标题旁的“?”", () => {
    vi.useFakeTimers();
    open();
    const cap = screen.getByTestId("wh-capacity");
    expect(cap.textContent).toBe(tw("loc.ui.wh.capacity_short", { used: 2, total: 140 }));
    fireEvent.pointerEnter(cap.parentElement as HTMLElement);
    act(() => void vi.advanceTimersByTime(5_000));
    const tip = screen.getByRole("tooltip").textContent ?? "";
    vi.useRealTimers();
    expect(tip).toContain(tw("loc.ui.wh.source.base", { slots: 120 }));
    expect(tip).toContain(tw("loc.ui.wh.source.realm", { slots: 20 }));
    expect(tip).not.toContain("成就");
    expect(within(dialog()).getByRole("button", { name: /说明/u })).toBeTruthy();
    expect(dialog().textContent).not.toContain(tw("loc.ui.wh.hint"));
  });

  it("右键或双击背包物品存入，右键或双击仓库物品取出；单击不动；整理按图标按钮", () => {
    const p = open();
    const bone = slotOf("wh-grid-bag", /妖兽骨/u);
    fireEvent.click(bone);
    expect(p.onStore).not.toHaveBeenCalled();
    const ctx = createEvent.contextMenu(bone);
    fireEvent(bone, ctx);
    expect(ctx.defaultPrevented).toBe(true);
    expect(p.onStore).toHaveBeenCalledWith("b1");
    fireEvent.doubleClick(bone);
    expect(p.onStore).toHaveBeenCalledTimes(2);
    fireEvent.contextMenu(slotOf("wh-grid-warehouse", /回春丹/u));
    fireEvent.doubleClick(slotOf("wh-grid-warehouse", /青锋剑/u));
    expect(vi.mocked(p.onTake).mock.calls).toEqual([["w2"], ["w1"]]);
    fireEvent.click(screen.getByRole("button", { name: tw("loc.ui.wh.sort") }));
    expect(p.onSort).toHaveBeenCalledTimes(1);
  });

  it("拖动：背包物品拖到仓库格存入，仓库物品拖到背包格取出；拖回原处不发命令", () => {
    const p = open();
    dragTo(slotOf("wh-grid-bag", /妖兽骨/u), screen.getByTestId("wh-grid-warehouse"));
    expect(p.onStore).toHaveBeenCalledWith("b1");
    dragTo(slotOf("wh-grid-warehouse", /回春丹/u), screen.getByTestId("wh-grid-bag"));
    expect(p.onTake).toHaveBeenCalledWith("w2");
    dragTo(slotOf("wh-grid-warehouse", /回春丹/u), screen.getByTestId("wh-grid-warehouse"));
    expect(p.onTake).toHaveBeenCalledTimes(1);
  });

  it("账号仓库：背包里的角色绑定物禁用并说明原因，右键、双击、拖动都不发存入", () => {
    const p = open({ kind: "account" });
    const blocked = screen.getByTestId("wh-grid-bag").querySelector(".ui-slot[data-state='disabled']") as HTMLElement;
    expect(blocked.getAttribute("title")).toBe(tw("loc.ui.wh.character_bound"));
    fireEvent.contextMenu(blocked);
    fireEvent.doubleClick(blocked);
    dragTo(blocked, screen.getByTestId("wh-grid-warehouse"));
    expect(p.onStore).not.toHaveBeenCalled();
    expect(screen.getByTestId("wh-bound-note").textContent).toContain(tw("loc.ui.wh.character_bound"));
  });

  it("角色仓库：角色绑定物可以存入", () => {
    const p = open();
    fireEvent.contextMenu(slotOf("wh-grid-bag", /本命剑/u));
    expect(p.onStore).toHaveBeenCalledWith("b2");
    expect(screen.queryByTestId("wh-bound-note")).toBeNull();
  });

  it("品类筛选在工具条里（不算页签）；搜索按图标展开输入框；筛选为空时显示当前筛选，一键清除后恢复", () => {
    open();
    const toolbar = within(dialog()).getByRole("toolbar");
    fireEvent.click(within(toolbar).getByRole("radio", { name: tw("loc.ui.wh.category.equipment") }));
    expect(screen.getByTestId("wh-grid-warehouse").querySelectorAll(".ui-slot")).toHaveLength(1);
    expect(within(toolbar).queryByRole("searchbox")).toBeNull();
    fireEvent.click(within(toolbar).getByRole("button", { name: tw("loc.ui.wh.search") }));
    fireEvent.change(within(toolbar).getByRole("searchbox"), { target: { value: "不存在" } });
    const empty = screen.getByTestId("wh-filter-empty");
    expect(empty.textContent).toContain("不存在");
    fireEvent.click(within(empty).getByRole("button", { name: tw("loc.ui.wh.clear_filter") }));
    expect(screen.getByTestId("wh-grid-warehouse").querySelectorAll(".ui-slot")).toHaveLength(140);
  });

  it("停靠的背包也有品类筛选（总指挥 2026-12-16）", () => {
    open();
    fireEvent.click(within(within(bagDialog()).getByRole("toolbar")).getByRole("radio", { name: tw("loc.ui.wh.category.equipment") }));
    expect(screen.getByTestId("wh-grid-bag").querySelectorAll(".ui-slot[data-state='ready'], .ui-slot[data-state='disabled']")).toHaveLength(1);
  });

  it("版本冲突：格子区上方提示“物品状态已变化”，说明已刷新、物品没有变化", () => {
    open({ conflict: true });
    expect(screen.getByTestId("wh-conflict").textContent).toBe(tw("loc.ui.wh.conflict"));
  });

  it("首次空：仓库没有物品时说明用途（角色仓库与账号仓库各一句）", () => {
    open({ warehouse: { ...WH, items: [] } });
    expect(screen.getByTestId("wh-first-empty").textContent).toBe(tw("loc.ui.wh.first_empty.character"));
    cleanup();
    open({ kind: "account", warehouse: { ...WH, items: [] } });
    expect(screen.getByTestId("wh-first-empty").textContent).toBe(tw("loc.ui.wh.first_empty.account"));
  });

  it("进入战斗或离开 NPC 距离：仓库显示为禁用并说明原因，停靠的背包不出现（04_ux/02 §3）", () => {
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
    const glyphs = [...document.querySelectorAll("[data-placeholder]")].map((g) => g.textContent).sort();
    expect(glyphs).toEqual(["材", "药", "装", "装"].sort());
    expect(dialog().querySelectorAll(".ui-icon").length).toBeGreaterThan(0);
  });
});
