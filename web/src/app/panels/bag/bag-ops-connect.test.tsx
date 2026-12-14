// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AssetResult } from "../../../gen/shj/v1/asset_pb";
import { AssetOperation, ContainerKind, StackCategory } from "../../../gen/shj/v1/asset_types_pb";
import { ErrorCode } from "../../../gen/shj/v1/errors_pb";
import { lookupCopy } from "../../../i18n";
import { errorCopyKey } from "../../../i18n/errors";
import { tb } from "../../../i18n/bag";
import { sequentialRequestIds } from "../../../net/request-id";
import { createFakeClock } from "../../../net/testing/fake-clock";
import { createAssetSession } from "../../../state/asset";
import { createFakeAssetNet } from "../../../state/asset/testing/fake-net";
import { container, instance, result, resultPayload, stack, sync, syncPayload } from "../../../state/asset/testing/fixtures";
import { applyAssetViewSync, containerEntries, EMPTY_ASSETS } from "../../../state/asset/view";
import { firstEmptySlot } from "./bag-ops-connect";
import type { BagCatalog } from "./bag-assets";
import { ConnectedBagWindow } from "./ConnectedBagWindow";

afterEach(cleanup);

const CATALOG: BagCatalog = { name: (k) => `名:${k}` };

const view = () =>
  sync({
    full: true,
    configHash: "cfg-1",
    containers: [container(ContainerKind.BAG, "bag", 6, ["pill", "herb1", "herb2", "eq-1"], 5n)],
    items: [instance("eq-1", { nameKey: "cfg.item.sword", version: 2n, slotId: "weapon" })],
    stacks: [
      stack("pill", 9n, { templateId: "pill_hp", nameKey: "cfg.item.pill", category: StackCategory.CONSUMABLE, version: 3n }),
      stack("herb1", 4n, { templateId: "mat_herb", nameKey: "cfg.item.herb1", version: 4n }),
      stack("herb2", 6n, { templateId: "mat_herb", nameKey: "cfg.item.herb2", version: 6n }),
    ],
  });

function setup() {
  const net = createFakeAssetNet();
  const session = createAssetSession({ net, clock: createFakeClock(0), requestIds: sequentialRequestIds("a"), clientBuild: "test" });
  session.start();
  render(<ConnectedBagWindow session={session} catalog={CATALOG} inline initial={{ x: 0, y: 0 }} onClose={vi.fn()} onGoWarehouse={vi.fn()} onGoSell={vi.fn()} />);
  act(() => net.deliver(syncPayload(view()), net.sentOf("assetViewRequest")[0]?.requestId));
  return { net, session };
}

interface Sent {
  operation: AssetOperation;
  requestId: string;
  targetIds: string[];
  expectedVersions: { targetId: string; version: bigint }[];
  body: { case: string; value: Record<string, unknown> };
}
const commands = (net: ReturnType<typeof createFakeAssetNet>): Sent[] => net.sentOf("assetCommand").map((s) => (s.payload as { value: Sent }).value);

const slot = (name: string): HTMLElement => screen.getByRole("button", { name: new RegExp(name, "u") });
const rightClick = (name: string): void => void fireEvent.contextMenu(slot(name), { clientX: 10, clientY: 10 });
const pick = (label: string): void => void fireEvent.click(within(screen.getByRole("menu")).getByRole("menuitem", { name: new RegExp(`^${label}`, "u") }));
function transfer(): DataTransfer {
  const data = new Map<string, string>();
  return { setData: (k: string, v: string) => void data.set(k, v), getData: (k: string) => data.get(k) ?? "", effectAllowed: "none", dropEffect: "none" } as unknown as DataTransfer;
}

describe("背包物品操作接资产命令（P2-C03）", () => {
  it("firstEmptySlot：按服务端格位找第一个空格；满了为 null", () => {
    const assets = applyAssetViewSync(EMPTY_ASSETS, view());
    expect(firstEmptySlot(assets)).toBe(4);
    const full = applyAssetViewSync(EMPTY_ASSETS, sync({ full: true, containers: [container(ContainerKind.BAG, "bag", 2, ["a", "b"])] }));
    expect(firstEmptySlot(full)).toBeNull();
    expect(firstEmptySlot(EMPTY_ASSETS)).toBeNull();
  });

  it("拖同模板堆叠到另一堆：发合并，带两边版本；拖到空格：发移动到该格", () => {
    const { net } = setup();
    const dt = transfer();
    fireEvent.dragStart(slot("名:cfg.item.herb1"), { dataTransfer: dt });
    fireEvent.drop(slot("名:cfg.item.herb2"), { dataTransfer: dt });
    const merge = commands(net)[0];
    expect(merge?.operation).toBe(AssetOperation.STACK_MERGE);
    expect(merge?.expectedVersions.map((v) => [v.targetId, v.version])).toEqual([["herb1", 4n], ["herb2", 6n]]);
    fireEvent.dragStart(slot("名:cfg.item.pill"), { dataTransfer: dt });
    fireEvent.drop(screen.getAllByRole("button", { name: /空/u })[1] as HTMLElement, { dataTransfer: dt });
    const move = commands(net)[1];
    expect(move?.operation).toBe(AssetOperation.ITEM_MOVE);
    expect(move?.body.value).toMatchObject({ itemId: "pill", toSlot: 5 });
  });

  it("双击消耗品：发使用；右键拆分：拆到第一个空格", () => {
    const { net } = setup();
    fireEvent.doubleClick(slot("名:cfg.item.pill"));
    expect(commands(net)[0]?.operation).toBe(AssetOperation.ITEM_USE);
    expect(commands(net)[0]?.body.value).toMatchObject({ itemId: "pill" });
    rightClick("名:cfg.item.herb2");
    pick(tb("loc.ui.bag.menu.split"));
    fireEvent.click(within(screen.getByRole("dialog", { name: tb("loc.ui.bag.split.title", { name: "名:cfg.item.herb2" }) })).getByRole("button", { name: tb("loc.ui.bag.split.confirm") }));
    const split = commands(net)[1];
    expect(split?.operation).toBe(AssetOperation.STACK_SPLIT);
    expect(split?.body.value).toMatchObject({ stackId: "herb2", amount: 1n, toContainer: ContainerKind.BAG, toSlot: 4 });
  });

  it("双击装备：发穿戴，部位取实例的 slot_id，带实例版本；结果等服务端（不在本地挪进装备栏）", () => {
    const { net, session } = setup();
    fireEvent.doubleClick(slot("名:cfg.item.sword"));
    const equip = commands(net)[0];
    expect(equip?.operation).toBe(AssetOperation.ITEM_EQUIP);
    expect(equip?.body.value).toMatchObject({ instanceId: "eq-1", equipSlot: "weapon" });
    expect(equip?.expectedVersions[0]).toMatchObject({ targetId: "eq-1", version: 2n });
    expect(containerEntries(session.get().assets, ContainerKind.BAG).some((e) => e.itemId === "eq-1")).toBe(true);
  });

  it("实例没有 slot_id 时也发穿戴，部位留空由服务端放进该部位（B07 合同）", () => {
    const net = createFakeAssetNet();
    const session = createAssetSession({ net, clock: createFakeClock(0), requestIds: sequentialRequestIds("a"), clientBuild: "test" });
    session.start();
    render(<ConnectedBagWindow session={session} catalog={CATALOG} inline initial={{ x: 0, y: 0 }} onClose={vi.fn()} onGoWarehouse={vi.fn()} onGoSell={vi.fn()} />);
    const noSlot = sync({ full: true, configHash: "cfg-1", containers: [container(ContainerKind.BAG, "bag", 6, ["eq-2"], 5n)], items: [instance("eq-2", { nameKey: "cfg.item.blade", version: 3n })] });
    act(() => net.deliver(syncPayload(noSlot), net.sentOf("assetViewRequest")[0]?.requestId));
    fireEvent.doubleClick(slot("名:cfg.item.blade"));
    expect(commands(net)[0]?.operation).toBe(AssetOperation.ITEM_EQUIP);
    expect(commands(net)[0]?.body.value).toMatchObject({ instanceId: "eq-2", equipSlot: "" });
  });

  it("锁定、解锁装备；丢弃整堆发 0，带版本", () => {
    const { net } = setup();
    rightClick("名:cfg.item.sword");
    pick(tb("loc.ui.bag.menu.lock"));
    expect(commands(net)[0]?.operation).toBe(AssetOperation.ITEM_LOCK);
    expect(commands(net)[0]?.expectedVersions[0]).toMatchObject({ targetId: "eq-1", version: 2n });
    rightClick("名:cfg.item.herb1");
    pick(tb("loc.ui.bag.menu.discard"));
    fireEvent.click(within(screen.getByRole("dialog", { name: tb("loc.ui.bag.discard.title") })).getByRole("button", { name: tb("loc.ui.bag.discard.confirm") }));
    const discard = commands(net)[1];
    expect(discard?.operation).toBe(AssetOperation.ITEM_DISCARD);
    expect(discard?.body.value).toMatchObject({ itemId: "herb1", amount: 0n });
  });

  it("命令被拒：提示条显示服务端错误码对应的文案，收起后消失", () => {
    const { net } = setup();
    fireEvent.doubleClick(slot("名:cfg.item.pill"));
    const sent = commands(net)[0] as Sent;
    act(() => net.deliver(resultPayload(result(sent.requestId, AssetResult.REJECTED, { errorCode: ErrorCode.BAG_ITEM_NOT_USABLE })), sent.requestId));
    const notice = screen.getByRole("alert");
    expect(notice.textContent).toContain(lookupCopy(errorCopyKey(ErrorCode.BAG_ITEM_NOT_USABLE)));
    fireEvent.click(within(notice).getByRole("button", { name: tb("loc.ui.bag.notice_dismiss") }));
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("丢弃被拒：原因留在确认框里，不进提示条", () => {
    const { net } = setup();
    rightClick("名:cfg.item.herb1");
    pick(tb("loc.ui.bag.menu.discard"));
    const dialog = screen.getByRole("dialog", { name: tb("loc.ui.bag.discard.title") });
    fireEvent.click(within(dialog).getByRole("button", { name: tb("loc.ui.bag.discard.confirm") }));
    const sent = commands(net)[0] as Sent;
    act(() => net.deliver(resultPayload(result(sent.requestId, AssetResult.REJECTED, { errorCode: ErrorCode.ASSET_ITEM_LOCKED })), sent.requestId));
    expect(screen.getByRole("dialog", { name: tb("loc.ui.bag.discard.title") }).textContent).toContain(lookupCopy(errorCopyKey(ErrorCode.ASSET_ITEM_LOCKED)));
    expect(screen.queryByTestId("bag-notice")).toBeNull();
  });

  it("整理：发整理，带容器版本；断线时禁用并带原因", () => {
    const { net } = setup();
    fireEvent.click(screen.getByRole("button", { name: tb("loc.ui.bag.sort") }));
    const sort = commands(net)[0];
    expect(sort?.operation).toBe(AssetOperation.CONTAINER_SORT);
    expect(sort?.expectedVersions[0]).toMatchObject({ targetId: "bag", version: 5n });
    act(() => net.setStatus("reconnecting"));
    expect(screen.getByRole("button", { name: tb("loc.ui.bag.sort") }).getAttribute("aria-disabled")).toBe("true");
  });
});
