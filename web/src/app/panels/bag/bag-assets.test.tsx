// @vitest-environment jsdom
import { act, cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AssetOperation, Binding, ContainerKind } from "../../../gen/shj/v1/asset_types_pb";
import { sequentialRequestIds } from "../../../net/request-id";
import { createFakeClock } from "../../../net/testing/fake-clock";
import { createAssetSession } from "../../../state/asset";
import { createFakeAssetNet } from "../../../state/asset/testing/fake-net";
import { container, fullView, instance, mark, stack, sync, syncPayload } from "../../../state/asset/testing/fixtures";
import { applyAssetViewSync, EMPTY_ASSETS } from "../../../state/asset/view";
import { bagViewFromAssets, type BagCatalog } from "./bag-assets";
import { ConnectedBagWindow } from "./ConnectedBagWindow";

afterEach(cleanup);

const CATALOG: BagCatalog = {
  name: (key) => `名:${key}`,
  stackCategory: (templateId) => (templateId.startsWith("pill") ? "consumable" : "material"),
  stackQuality: () => "fan",
};

const notBusy = () => false;

describe("背包视图由资产状态层填充（P2-C01 接线）", () => {
  it("没有背包快照时为空（窗口显示加载中，不显示 0 格）", () => {
    expect(bagViewFromAssets(EMPTY_ASSETS, CATALOG, notBusy)).toBeNull();
  });

  it("按服务端格位排物品；装备与堆叠的名称、品阶、品类、数量、绑定、锁定都取自视图", () => {
    const assets = applyAssetViewSync(
      EMPTY_ASSETS,
      sync({
        full: true,
        containers: [container(ContainerKind.BAG, "bag", 30, ["st-2", "eq-1", "st-1"])],
        items: [instance("eq-1", { qualityId: "bao", locked: true, binding: Binding.UNBOUND })],
        stacks: [stack("st-1", 12n, { templateId: "mat_herb" }), stack("st-2", 3n, { templateId: "pill_hp", binding: Binding.UNBOUND })],
      }),
    );
    const bag = bagViewFromAssets(assets, CATALOG, notBusy);
    expect(bag?.capacity).toMatchObject({ used: 3, total: 30 });
    expect(bag?.items.map((i) => [i.instanceId, i.name, i.quality, i.category, i.count, i.bound, i.locked])).toEqual([
      ["st-2", "名:cfg.item.mat_herb", "fan", "consumable", 3, false, false],
      ["eq-1", "名:cfg.item.eq_sword", "bao", "equipment", 1, false, true],
      ["st-1", "名:cfg.item.mat_herb", "fan", "material", 12, true, false],
    ]);
  });

  it("待处理的实例标为 pending（格子显示锁定角标）", () => {
    const assets = applyAssetViewSync(EMPTY_ASSETS, fullView());
    const bag = bagViewFromAssets(assets, CATALOG, (id) => id === "st-1");
    expect(bag?.items.map((i) => i.pending)).toEqual([false, true]);
  });

  it("接到会话的背包窗口：快照前加载中，快照后显示物品，待处理物品带角标", () => {
    const net = createFakeAssetNet();
    const session = createAssetSession({ net, clock: createFakeClock(0), requestIds: sequentialRequestIds("a"), clientBuild: "test" });
    session.start();
    render(<ConnectedBagWindow session={session} catalog={CATALOG} inline initial={{ x: 0, y: 0 }} onClose={vi.fn()} onGoWarehouse={vi.fn()} onGoSell={vi.fn()} />);
    expect(screen.queryByTestId("bag-grid")).toBeNull();
    const view = fullView();
    view.pending = [mark("x-1", AssetOperation.ITEM_DISCARD, ["eq-1"])];
    act(() => net.deliver(syncPayload(view), net.sentOf("assetViewRequest")[0]?.requestId));
    const grid = screen.getByTestId("bag-grid");
    expect(grid.querySelectorAll(".ui-slot[data-state='ready']")).toHaveLength(2);
    expect(grid.querySelectorAll(".ui-slot")).toHaveLength(30);
    expect(grid.querySelectorAll("[data-badge='pending']")).toHaveLength(1);
  });
});
