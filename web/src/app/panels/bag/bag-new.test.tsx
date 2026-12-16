// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ContainerKind, StackCategory } from "../../../gen/shj/v1/asset_types_pb";
import { sequentialRequestIds } from "../../../net/request-id";
import { createFakeClock } from "../../../net/testing/fake-clock";
import { tw } from "../../../i18n/warehouse";
import { createAssetSession } from "../../../state/asset";
import { createFakeAssetNet } from "../../../state/asset/testing/fake-net";
import { container, instance, stack, sync, syncPayload } from "../../../state/asset/testing/fixtures";
import type { BagCatalog } from "./bag-assets";
import { ConnectedBagWindow } from "./ConnectedBagWindow";

afterEach(cleanup);

const CATALOG: BagCatalog = { name: (key) => `名:${key}` };

// 总指挥裁决（2026-12-02）：“新获得”由客户端本地判定。本次登录以来经增量新进背包的实例标“新”，悬停或打开对应品类页签后清除。
function setup() {
  const net = createFakeAssetNet();
  const session = createAssetSession({ net, clock: createFakeClock(0), requestIds: sequentialRequestIds("n"), clientBuild: "test" });
  session.start();
  act(() => net.deliver(syncPayload(sync({ full: true, containers: [container(ContainerKind.BAG, "bag", 10, ["eq-1"])], items: [instance("eq-1")] })), net.sentOf("assetViewRequest")[0]?.requestId));
  render(<ConnectedBagWindow session={session} catalog={CATALOG} inline initial={{ x: 0, y: 0 }} onClose={vi.fn()} onGoWarehouse={vi.fn()} onGoSell={vi.fn()} />);
  const arrive = (): void =>
    act(() => net.deliver(syncPayload(sync({ full: false, containers: [container(ContainerKind.BAG, "bag", 10, ["eq-1", "eq-2", "st-1"])], items: [instance("eq-2")], stacks: [stack("st-1", 3n, { category: StackCategory.MATERIAL })] }))));
  return { arrive };
}

describe("背包的“新获得”标记（本地判定）", () => {
  it("登录时就在背包里的不标新；之后经增量进来的标新", () => {
    const { arrive } = setup();
    expect(document.querySelectorAll("[data-badge='new']")).toHaveLength(0);
    arrive();
    expect(document.querySelectorAll("[data-badge='new']")).toHaveLength(2);
  });

  it("悬停后清除", () => {
    const { arrive } = setup();
    arrive();
    const slot = screen.getAllByRole("button").find((b) => b.querySelector("[data-badge='new']") !== null);
    expect(slot).toBeDefined();
    fireEvent.pointerEnter(slot as HTMLElement);
    expect(document.querySelectorAll("[data-badge='new']")).toHaveLength(1);
  });

  it("筛到对应品类后清除该品类的新物品", () => {
    const { arrive } = setup();
    arrive();
    fireEvent.click(screen.getByRole("radio", { name: tw("loc.ui.wh.category.material") }));
    fireEvent.click(screen.getByRole("radio", { name: tw("loc.ui.wh.category.all") }));
    expect(document.querySelectorAll("[data-badge='new']")).toHaveLength(1);
  });
});
