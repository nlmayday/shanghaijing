// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { tb } from "../../../i18n/bag";
import type { DialogStateProps } from "../../../state/asset";
import { sampleDetail } from "../../dev/gallery-item-samples";
import { BagWindow } from "./BagWindow";
import type { BagItem, BagView } from "./bag-model";
import type { BagOps, ItemOp } from "./bag-ops";

afterEach(cleanup);

const item = (instanceId: string, over: Partial<BagItem> = {}): BagItem => ({ instanceId, name: `物品${instanceId}`, quality: "ling", category: "material", count: 1, bound: false, locked: false, ...over });

const BAG: BagView = {
  capacity: { used: 4, total: 10, sources: [{ kind: "base", slots: 10 }], nextFreeExpandNode: null },
  items: [
    item("pill", { name: "回春丹", category: "consumable", count: 12, slot: 0 }),
    item("sword", { name: "青锋剑", category: "equipment", quality: "bao", slot: 1 }),
    item("locked", { name: "镇山印", category: "equipment", locked: true, slot: 2 }),
    item("herb", { name: "灵草", count: 5, slot: 3 }),
  ],
};

function makeOps(over: Partial<BagOps> = {}): BagOps {
  return {
    state: () => ({ state: "idle" }),
    sortState: { state: "idle" },
    notice: null,
    onMove: vi.fn(),
    onUse: vi.fn(),
    onEquip: vi.fn(),
    onLock: vi.fn(),
    onUnlock: vi.fn(),
    onSplit: vi.fn(),
    onDiscard: vi.fn(),
    onSort: vi.fn(),
    onDismiss: vi.fn(),
    onDismissNotice: vi.fn(),
    ...over,
  };
}

const open = (ops: BagOps | undefined, bag: BagView = BAG) => render(<BagWindow phase="ready" bag={bag} ops={ops} inline initial={{ x: 0, y: 0 }} onClose={vi.fn()} onGoWarehouse={vi.fn()} onGoSell={vi.fn()} />);
const slot = (name: string): HTMLElement => screen.getByRole("button", { name: new RegExp(name, "u") });
const confirm = (title: string): HTMLElement => screen.getByRole("dialog", { name: title });
const SPLIT_TITLE = tb("loc.ui.bag.split.title", { name: "回春丹" });
const DISCARD_TITLE = tb("loc.ui.bag.discard.title");
const menu = (): HTMLElement => screen.getByRole("menu", { name: tb("loc.ui.bag.menu.title") });
const rightClick = (name: string): void => void fireEvent.contextMenu(slot(name), { clientX: 50, clientY: 60 });
const pick = (label: string): void => void fireEvent.click(within(menu()).getByRole("menuitem", { name: new RegExp(`^${label}`, "u") }));

function transfer(): DataTransfer {
  const data = new Map<string, string>();
  return { setData: (k: string, v: string) => void data.set(k, v), getData: (k: string) => data.get(k) ?? "", effectAllowed: "none", dropEffect: "none" } as unknown as DataTransfer;
}

describe("背包物品操作（P2-C03）", () => {
  it("右键消耗品：菜单有使用、拆分、锁定、丢弃；点使用提交使用意图并收起菜单", () => {
    const ops = makeOps();
    open(ops);
    rightClick("回春丹");
    expect(within(menu()).getAllByRole("menuitem").map((m) => m.textContent)).toEqual([tb("loc.ui.bag.menu.use"), tb("loc.ui.bag.menu.split"), tb("loc.ui.bag.menu.lock"), tb("loc.ui.bag.menu.discard")]);
    pick(tb("loc.ui.bag.menu.use"));
    expect(ops.onUse).toHaveBeenCalledWith("pill");
    expect(screen.queryByRole("menu")).toBeNull();
  });

  it("没有 ops 时右键没有菜单；双击只对消耗品使用", () => {
    open(undefined);
    rightClick("回春丹");
    expect(screen.queryByRole("menu")).toBeNull();
    cleanup();
    const ops = makeOps();
    open(ops);
    fireEvent.doubleClick(slot("青锋剑"));
    expect(ops.onUse).not.toHaveBeenCalled();
    fireEvent.doubleClick(slot("回春丹"));
    expect(ops.onUse).toHaveBeenCalledWith("pill");
  });

  it("冷却中的消耗品双击不提交使用（服务端也会拒，这里不发）", () => {
    const ops = makeOps();
    const cooling: BagView = { ...BAG, items: BAG.items.map((i) => (i.instanceId === "pill" ? { ...i, cooldown: { leftMs: 3000, totalMs: 30000 } } : i)) };
    open(ops, cooling);
    fireEvent.doubleClick(slot("回春丹"));
    expect(ops.onUse).not.toHaveBeenCalled();
  });

  // 总指挥 2026-12-15：冷却中双击没反应，玩家以为喝了药。双击要告诉玩家还剩多久（精确到 0.1 秒）。
  it("冷却中的消耗品双击：背包提示条写“冷却中，还剩 2.3 秒”", () => {
    const ops = makeOps();
    const cooling: BagView = { ...BAG, items: BAG.items.map((i) => (i.instanceId === "pill" ? { ...i, cooldown: { leftMs: 2250, totalMs: 5000 } } : i)) };
    open(ops, cooling);
    fireEvent.doubleClick(slot("回春丹"));
    expect(screen.getByTestId("bag-notice").textContent).toContain("冷却中，还剩 2.3 秒");
  });

  it("锁定物：菜单里解锁可用，丢弃禁用并写原因；点禁用的丢弃不弹确认框", () => {
    const ops = makeOps();
    open(ops);
    rightClick("镇山印");
    const discard = within(menu()).getByRole("menuitem", { name: new RegExp(tb("loc.ui.bag.menu.discard"), "u") });
    expect(discard.getAttribute("aria-disabled")).toBe("true");
    expect(discard.textContent).toContain(tb("loc.ui.bag.menu.discard_locked"));
    fireEvent.click(discard);
    expect(screen.queryByRole("dialog", { name: DISCARD_TITLE })).toBeNull();
    pick(tb("loc.ui.bag.menu.unlock"));
    expect(ops.onUnlock).toHaveBeenCalledWith("locked");
  });

  it("装备：双击或右键“穿上”提交穿戴意图（PC MMO 通行操作）", () => {
    const ops = makeOps();
    open(ops);
    fireEvent.doubleClick(slot("青锋剑"));
    expect(ops.onEquip).toHaveBeenCalledWith("sword");
    rightClick("青锋剑");
    expect(within(menu()).getAllByRole("menuitem")[0]?.textContent).toBe(tb("loc.ui.bag.menu.equip"));
    pick(tb("loc.ui.bag.menu.equip"));
    expect(ops.onEquip).toHaveBeenCalledTimes(2);
  });

  it("锁定：装备菜单的锁定项提交锁定意图", () => {
    const ops = makeOps();
    open(ops);
    rightClick("青锋剑");
    pick(tb("loc.ui.bag.menu.lock"));
    expect(ops.onLock).toHaveBeenCalledWith("sword");
  });

  it("拆分：弹数量框，范围 1 到 数量-1；确认提交拆分意图；背包已满时拆分禁用并说明", () => {
    const ops = makeOps();
    open(ops);
    rightClick("回春丹");
    pick(tb("loc.ui.bag.menu.split"));
    const dialog = confirm(SPLIT_TITLE);
    const input = within(dialog).getByRole("textbox") as HTMLInputElement;
    expect(input.value).toBe("1");
    fireEvent.change(input, { target: { value: "99" } });
    expect(input.value).toBe("11");
    fireEvent.change(input, { target: { value: "4" } });
    fireEvent.click(within(dialog).getByRole("button", { name: tb("loc.ui.bag.split.confirm") }));
    expect(ops.onSplit).toHaveBeenCalledWith("pill", 4);
    cleanup();
    open(makeOps(), { ...BAG, capacity: { ...BAG.capacity, total: 4 } });
    rightClick("回春丹");
    const split = within(menu()).getByRole("menuitem", { name: new RegExp(tb("loc.ui.bag.menu.split"), "u") });
    expect(split.getAttribute("aria-disabled")).toBe("true");
    expect(split.textContent).toContain(tb("loc.ui.bag.menu.split_full"));
  });

  it("丢弃：确认框显示物品名、品阶、数量与不可逆说明，不默认勾选任何东西；默认整堆（0）", () => {
    const ops = makeOps();
    open(ops);
    rightClick("回春丹");
    pick(tb("loc.ui.bag.menu.discard"));
    const dialog = confirm(DISCARD_TITLE);
    expect(dialog.textContent).toContain("回春丹");
    expect(dialog.textContent).toContain("灵品");
    expect(dialog.textContent).toContain(tb("loc.ui.bag.discard.fact_quantity", { count: 12 }));
    expect(dialog.textContent).toContain(tb("loc.ui.bag.discard.result"));
    expect(dialog.querySelectorAll("input[type=checkbox]:checked")).toHaveLength(0);
    expect((within(dialog).getByRole("textbox") as HTMLInputElement).value).toBe("12");
    fireEvent.click(within(dialog).getByRole("button", { name: tb("loc.ui.bag.discard.confirm") }));
    expect(ops.onDiscard).toHaveBeenCalledWith("pill", 0);
  });

  it("丢弃可改数量：只丢一部分时提交该数量；单件装备没有数量框", () => {
    const ops = makeOps();
    open(ops);
    rightClick("回春丹");
    pick(tb("loc.ui.bag.menu.discard"));
    fireEvent.change(within(confirm(DISCARD_TITLE)).getByRole("textbox"), { target: { value: "3" } });
    fireEvent.click(within(confirm(DISCARD_TITLE)).getByRole("button", { name: tb("loc.ui.bag.discard.confirm") }));
    expect(ops.onDiscard).toHaveBeenCalledWith("pill", 3);
    cleanup();
    open(ops);
    rightClick("青锋剑");
    pick(tb("loc.ui.bag.menu.discard"));
    expect(within(confirm(DISCARD_TITLE)).queryByRole("textbox")).toBeNull();
  });

  it("丢弃对话框按命令状态显示：错误原因留在框里；取消收起结果；成功后自动关闭", () => {
    const states: Record<string, DialogStateProps> = { discard: { state: "error", errorText: "物品已锁定，不能丢弃" } };
    const ops = makeOps({ state: (op: ItemOp) => states[op] ?? { state: "idle" } });
    const { rerender } = open(ops);
    rightClick("回春丹");
    pick(tb("loc.ui.bag.menu.discard"));
    expect(confirm(DISCARD_TITLE).textContent).toContain("物品已锁定，不能丢弃");
    fireEvent.click(within(confirm(DISCARD_TITLE)).getByRole("button", { name: "取消" }));
    expect(ops.onDismiss).toHaveBeenCalledWith("discard", "pill");
    expect(screen.queryByRole("dialog", { name: DISCARD_TITLE })).toBeNull();
    rightClick("回春丹");
    pick(tb("loc.ui.bag.menu.discard"));
    const done = makeOps({ state: (op: ItemOp) => (op === "discard" ? { state: "success" } : { state: "idle" }), onDismiss: ops.onDismiss });
    rerender(<BagWindow phase="ready" bag={BAG} ops={done} inline initial={{ x: 0, y: 0 }} onClose={vi.fn()} onGoWarehouse={vi.fn()} onGoSell={vi.fn()} />);
    expect(screen.queryByRole("dialog", { name: DISCARD_TITLE })).toBeNull();
  });

  it("拖物品到另一件物品或空格：报告落点；有 ops 时按格位摆放空格", () => {
    const ops = makeOps();
    open(ops);
    const dt = transfer();
    fireEvent.dragStart(slot("回春丹"), { dataTransfer: dt });
    fireEvent.drop(slot("灵草"), { dataTransfer: dt });
    expect(ops.onMove).toHaveBeenCalledWith("pill", { kind: "item", id: "herb" });
    const blanks = screen.getAllByRole("button", { name: /空/u });
    expect(blanks).toHaveLength(6);
    fireEvent.dragStart(slot("灵草"), { dataTransfer: dt });
    fireEvent.drop(blanks[0] as HTMLElement, { dataTransfer: dt });
    expect(ops.onMove).toHaveBeenLastCalledWith("herb", { kind: "slot", slot: 4 });
  });

  it("整理按钮提交整理；断线时禁用并带原因；被拒的服务端原因显示在提示条里并可收起", () => {
    const ops = makeOps({ sortState: { state: "disabled", disabledReason: "连接中断" }, notice: "背包已满，物品没有变化" });
    open(ops);
    const sort = screen.getByRole("button", { name: tb("loc.ui.bag.sort") });
    expect(sort.getAttribute("aria-disabled")).toBe("true");
    expect(screen.getByText("连接中断")).toBeTruthy();
    expect(screen.getByRole("alert").textContent).toContain("背包已满，物品没有变化");
    fireEvent.click(within(screen.getByRole("alert")).getByRole("button", { name: tb("loc.ui.bag.notice_dismiss") }));
    expect(ops.onDismissNotice).toHaveBeenCalled();
    cleanup();
    const ok = makeOps();
    open(ok);
    fireEvent.click(screen.getByRole("button", { name: tb("loc.ui.bag.sort") }));
    expect(ok.onSort).toHaveBeenCalled();
  });

  it("待处理物品：右键菜单全部禁用，不能拖起", () => {
    const ops = makeOps();
    open(ops, { ...BAG, items: [item("pill", { name: "回春丹", category: "consumable", count: 2, slot: 0, pending: true })] });
    rightClick("回春丹");
    for (const m of within(menu()).getAllByRole("menuitem")) expect(m.getAttribute("aria-disabled")).toBe("true");
    fireEvent.doubleClick(slot("回春丹"));
    expect(ops.onUse).not.toHaveBeenCalled();
  });

  // P2-C03：右键“查看详情”打开钉住的详情卡（与悬停提示同一份内容），关掉才消失；打开装备或兽魂实例的详情报 onInspect（调用方发 asset.instance.inspected）。
  it("右键“查看详情”：钉住详情卡，报 onInspect 一次；堆叠物品不报；没有提示的物品菜单里没有这一项", () => {
    const onInspect = vi.fn();
    const detail = sampleDetail();
    const bag: BagView = {
      ...BAG,
      items: BAG.items.map((i) =>
        i.instanceId === "sword" ? { ...i, tip: { kind: "equipment" as const, detail } } : i.instanceId === "herb" ? { ...i, tip: { kind: "stack" as const, detail: { name: "灵草", quality: "ling" as const, bound: false } } } : i,
      ),
    };
    render(<BagWindow phase="ready" bag={bag} ops={makeOps()} onInspect={onInspect} inline initial={{ x: 0, y: 0 }} onClose={vi.fn()} onGoWarehouse={vi.fn()} onGoSell={vi.fn()} />);
    rightClick("回春丹");
    expect(within(menu()).queryByRole("menuitem", { name: tb("loc.ui.bag.menu.detail") })).toBeNull();
    fireEvent.keyDown(menu(), { key: "Escape" });
    rightClick("青锋剑");
    expect(within(menu()).getAllByRole("menuitem")[0]?.textContent).toBe(tb("loc.ui.bag.menu.detail"));
    pick(tb("loc.ui.bag.menu.detail"));
    const card = screen.getByRole("dialog", { name: tb("loc.ui.bag.detail.title", { name: "青锋剑" }) });
    expect(card.textContent).toContain(detail.name);
    expect(onInspect).toHaveBeenCalledTimes(1);
    expect(onInspect).toHaveBeenCalledWith("sword");
    fireEvent.click(within(card).getByRole("button", { name: tb("loc.ui.bag.detail.close") }));
    expect(screen.queryByRole("dialog", { name: tb("loc.ui.bag.detail.title", { name: "青锋剑" }) })).toBeNull();
    rightClick("灵草");
    pick(tb("loc.ui.bag.menu.detail"));
    expect(screen.getByRole("dialog", { name: tb("loc.ui.bag.detail.title", { name: "灵草" }) })).toBeTruthy();
    expect(onInspect).toHaveBeenCalledTimes(1);
  });
});
