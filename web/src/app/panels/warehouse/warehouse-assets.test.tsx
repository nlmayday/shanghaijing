// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AssetResult, AssetViewKind } from "../../../gen/shj/v1/asset_pb";
import { AssetOperation, Binding, CapacitySourceKind, ContainerKind, ExpansionKind, ItemLocation } from "../../../gen/shj/v1/asset_types_pb";
import { ErrorCode } from "../../../gen/shj/v1/errors_pb";
import { sequentialRequestIds } from "../../../net/request-id";
import { createFakeClock } from "../../../net/testing/fake-clock";
import { createAssetSession } from "../../../state/asset";
import { createFakeAssetNet } from "../../../state/asset/testing/fake-net";
import { container, instance, mark, result, resultPayload, stack, sync, syncPayload } from "../../../state/asset/testing/fixtures";
import { applyAssetViewSync, EMPTY_ASSETS } from "../../../state/asset/view";
import type { BagCatalog } from "../bag/bag-assets";
import { ConnectedWarehouseWindow } from "./ConnectedWarehouseWindow";
import { warehouseViewsFromAssets } from "./warehouse-assets";

afterEach(cleanup);

const CATALOG: BagCatalog = { name: (k) => `名:${k}` };
const notBusy = () => false;

const view = () =>
  sync({
    full: true,
    configHash: "cfg-1",
    containers: [
      container(ContainerKind.BAG, "bag", 30, ["eq-1", "st-1"], 3n),
      container(ContainerKind.CHAR_WAREHOUSE, "wh-char", 40, ["eq-3"], 8n),
      container(ContainerKind.ACCOUNT_WAREHOUSE, "wh-acct", 40, [], 2n),
    ],
    items: [instance("eq-1", { version: 5n }), instance("eq-3", { location: ItemLocation.CHAR_WAREHOUSE, version: 9n })],
    stacks: [stack("st-1", 12n, { binding: Binding.CHARACTER, version: 4n })],
  });

describe("仓库视图由资产状态层填充", () => {
  it("没有仓库或背包快照时为空（显示加载中）", () => {
    expect(warehouseViewsFromAssets(EMPTY_ASSETS, "character", CATALOG, notBusy)).toBeNull();
  });

  it("角色仓库与背包各取自己的容器；容量取服务端；角色绑定标记取自绑定字段", () => {
    const v = warehouseViewsFromAssets(applyAssetViewSync(EMPTY_ASSETS, view()), "character", CATALOG, notBusy);
    expect(v?.warehouse.capacity).toMatchObject({ used: 1, total: 40 });
    expect(v?.warehouse.items.map((i) => i.instanceId)).toEqual(["eq-3"]);
    expect(v?.bag.items.map((i) => [i.instanceId, i.characterBound === true])).toEqual([
      ["eq-1", false],
      ["st-1", true],
    ]);
  });

  it("仓库容量来源与下一次扩容取自服务端（S07b）：角色仓库按境界突破加格，账号仓库付费余量", () => {
    const wh = sync({
      full: true,
      containers: [
        container(ContainerKind.BAG, "bag", 30, []),
        container(ContainerKind.CHAR_WAREHOUSE, "wh-char", 50, [], 1n, [], { capacitySources: [{ kind: CapacitySourceKind.BASE, slots: 40 }, { kind: CapacitySourceKind.REALM_BREAKTHROUGH, slots: 10 }], nextExpansion: { kind: ExpansionKind.REALM_BREAKTHROUGH, node: 12, bonusSlots: 10 }, capacityLimit: 240 }),
        container(ContainerKind.ACCOUNT_WAREHOUSE, "wh-acct", 40, [], 1n, [], { capacitySources: [{ kind: CapacitySourceKind.BASE, slots: 40 }], nextExpansion: { kind: ExpansionKind.PAID_CONVENIENCE, node: 0, bonusSlots: 40 }, capacityLimit: 80 }),
      ],
    });
    const assets = applyAssetViewSync(EMPTY_ASSETS, wh);
    const ch = warehouseViewsFromAssets(assets, "character", CATALOG, notBusy)?.warehouse.capacity;
    expect(ch).toMatchObject({ total: 50, sources: [{ kind: "base", slots: 40 }, { kind: "realm", slots: 10 }], nextFreeExpandNode: 12, limit: 240 });
    const ac = warehouseViewsFromAssets(assets, "account", CATALOG, notBusy)?.warehouse.capacity;
    expect(ac).toMatchObject({ nextFreeExpandNode: null, nextExpansion: { kind: "paid", bonusSlots: 40 }, limit: 80 });
  });

  it("账号仓库页取账号仓库容器；待处理物品标 pending", () => {
    const v = warehouseViewsFromAssets(applyAssetViewSync(EMPTY_ASSETS, view()), "account", CATALOG, (id) => id === "eq-1");
    expect(v?.warehouse.items).toEqual([]);
    expect(v?.warehouse.capacity.total).toBe(40);
    expect(v?.bag.items[0]?.pending).toBe(true);
  });
});

function setup() {
  const net = createFakeAssetNet();
  const session = createAssetSession({ net, clock: createFakeClock(0), requestIds: sequentialRequestIds("w"), clientBuild: "test" });
  session.start();
  return { net, session };
}

function loaded() {
  const s = setup();
  act(() => s.net.deliver(syncPayload(view()), s.net.sentOf("assetViewRequest")[0]?.requestId));
  return s;
}

const renderWindow = (s: ReturnType<typeof setup>, kind: "character" | "account" = "character") =>
  render(<ConnectedWarehouseWindow session={s.session} catalog={CATALOG} npcEntityId={77n} kind={kind} inline initial={{ x: 0, y: 0 }} onClose={vi.fn()} closedReason={null} />);

const lastCommand = (net: ReturnType<typeof setup>["net"]) => {
  const sent = net.sentOf("assetCommand");
  const p = sent[sent.length - 1]?.payload;
  return { requestId: sent[sent.length - 1]?.requestId ?? "", cmd: p?.case === "assetCommand" ? p.value : null, count: sent.length };
};

describe("接到资产会话的仓库窗口", () => {
  it("快照前加载中", () => {
    renderWindow(setup());
    expect(screen.queryByTestId("wh-grid-bag")).toBeNull();
  });

  it("右键背包里的装备：发一条存入命令（带 NPC、版本），连点只发一条；结果前视图不变", () => {
    const s = loaded();
    renderWindow(s);
    const first = screen.getByTestId("wh-grid-bag").querySelector("button") as HTMLElement;
    for (let i = 0; i < 4; i += 1) fireEvent.contextMenu(first);
    const { cmd, count } = lastCommand(s.net);
    expect(count).toBe(1);
    expect(cmd?.operation).toBe(AssetOperation.WAREHOUSE_DEPOSIT);
    expect(cmd?.body).toMatchObject({ case: "warehouseDeposit", value: { warehouse: ContainerKind.CHAR_WAREHOUSE, npcEntityId: 77n } });
    expect(cmd?.expectedVersions[0]).toMatchObject({ targetId: "eq-1", version: 5n });
    expect(screen.getByTestId("wh-grid-warehouse").querySelectorAll(".ui-slot[data-state='ready']")).toHaveLength(1);
  });

  it("双击仓库物品：发取出命令", () => {
    const s = loaded();
    renderWindow(s);
    fireEvent.doubleClick(screen.getByTestId("wh-grid-warehouse").querySelector("button") as HTMLElement);
    const { cmd } = lastCommand(s.net);
    expect(cmd?.operation).toBe(AssetOperation.WAREHOUSE_WITHDRAW);
    expect(cmd?.expectedVersions[0]).toMatchObject({ targetId: "eq-3", version: 9n });
  });

  it("账号仓库页：角色绑定的堆叠不能存入（按钮禁用，不发命令）", () => {
    const s = loaded();
    renderWindow(s, "account");
    const slots = screen.getByTestId("wh-grid-bag").querySelectorAll(".ui-slot");
    fireEvent.contextMenu(slots[1] as HTMLElement);
    expect(s.net.sentOf("assetCommand")).toHaveLength(0);
    expect(screen.getByTestId("wh-bound-note")).toBeTruthy();
  });

  it("整理：发 container_sort，目标与期望版本是仓库容器；等待期间按钮不可重复点", () => {
    const s = loaded();
    renderWindow(s);
    const btn = screen.getByRole("button", { name: "整理" });
    fireEvent.click(btn);
    fireEvent.click(btn);
    const { cmd, count } = lastCommand(s.net);
    expect(count).toBe(1);
    expect(cmd?.operation).toBe(AssetOperation.CONTAINER_SORT);
    expect(cmd?.targetIds).toEqual(["wh-char"]);
    expect(cmd?.expectedVersions[0]).toMatchObject({ targetId: "wh-char", version: 8n });
  });

  it("版本冲突：显示“物品状态已变化”，重新取容器视图，资产不变", () => {
    const s = loaded();
    renderWindow(s);
    fireEvent.contextMenu(screen.getByTestId("wh-grid-bag").querySelector("button") as HTMLElement);
    const { requestId } = lastCommand(s.net);
    const before = s.net.sentOf("assetViewRequest").length;
    act(() => s.net.deliver(resultPayload(result(requestId, AssetResult.REJECTED, { errorCode: ErrorCode.ASSET_STALE_VERSION })), requestId));
    expect(screen.getByTestId("wh-conflict")).toBeTruthy();
    const views = s.net.sentOf("assetViewRequest");
    expect(views.length).toBe(before + 1);
    const asked = views[views.length - 1]?.payload;
    expect(asked?.case === "assetViewRequest" && asked.value.kinds).toContain(AssetViewKind.CONTAINERS);
    expect(screen.getByTestId("wh-grid-warehouse").querySelectorAll(".ui-slot[data-state='ready']")).toHaveLength(1);
  });

  it("其他被拒（仓库满）：显示服务端原因，物品不动", () => {
    const s = loaded();
    renderWindow(s);
    fireEvent.contextMenu(screen.getByTestId("wh-grid-bag").querySelector("button") as HTMLElement);
    const { requestId } = lastCommand(s.net);
    act(() => s.net.deliver(resultPayload(result(requestId, AssetResult.REJECTED, { errorCode: ErrorCode.WAREHOUSE_FULL })), requestId));
    expect(screen.queryByTestId("wh-conflict")).toBeNull();
    expect(screen.getByTestId("wh-error")).toBeTruthy();
  });

  it("待处理的物品右键不发命令", () => {
    const s = setup();
    const v = view();
    v.pending = [mark("x-1", AssetOperation.ITEM_DISCARD, ["eq-1"])];
    act(() => s.net.deliver(syncPayload(v), s.net.sentOf("assetViewRequest")[0]?.requestId));
    renderWindow(s);
    fireEvent.contextMenu(screen.getByTestId("wh-grid-bag").querySelector("button") as HTMLElement);
    expect(s.net.sentOf("assetCommand")).toHaveLength(0);
  });
});
