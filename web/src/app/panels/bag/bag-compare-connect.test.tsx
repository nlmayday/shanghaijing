// @vitest-environment jsdom
// P2-C04：背包悬停装备向服务端取对比，提示里的差值照回复显示；已穿装备没变时同一件只取一次。
import { create } from "@bufbuild/protobuf";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { CompareVerdict, ItemCompareEntrySchema, ItemCompareReplySchema } from "../../../gen/shj/v1/asset_views_pb";
import { ContainerKind } from "../../../gen/shj/v1/asset_types_pb";
import { sequentialRequestIds } from "../../../net/request-id";
import { createFakeClock } from "../../../net/testing/fake-clock";
import { createAssetSession } from "../../../state/asset";
import { createItemCompare } from "../../../state/asset/compare";
import { createFakeAssetNet } from "../../../state/asset/testing/fake-net";
import { container, instance, sync, syncPayload } from "../../../state/asset/testing/fixtures";
import { ConnectedBagWindow } from "./ConnectedBagWindow";

afterEach(cleanup);

describe("背包装备提示的服务端对比", () => {
  it("悬停才请求、只请求一次；回复的差值进提示", () => {
    const net = createFakeAssetNet();
    const session = createAssetSession({ net, clock: createFakeClock(0), requestIds: sequentialRequestIds("c"), clientBuild: "test" });
    session.start();
    act(() => net.deliver(syncPayload(sync({ full: true, containers: [container(ContainerKind.BAG, "bag", 10, ["eq-1"])], items: [instance("eq-1", { slotId: "weapon" })] })), net.sentOf("assetViewRequest")[0]?.requestId));
    const compare = createItemCompare(net);
    render(<ConnectedBagWindow session={session} catalog={{ name: (k) => `名:${k}` }} compare={compare} inline initial={{ x: 0, y: 0 }} onClose={vi.fn()} onGoWarehouse={vi.fn()} onGoSell={vi.fn()} />);
    expect(net.sentOf("itemCompareRequest")).toHaveLength(0);
    const cell = screen.getByTestId("bag-grid").querySelector(".bag__cell button") as HTMLElement;
    fireEvent.pointerEnter(cell);
    fireEvent.pointerLeave(cell);
    fireEvent.pointerEnter(cell);
    expect(net.sentOf("itemCompareRequest")).toHaveLength(1);
    const reply = create(ItemCompareReplySchema, { itemId: "eq-1", equippable: true, panelVersion: 1n, entries: [create(ItemCompareEntrySchema, { equipSlot: "weapon", verdict: CompareVerdict.EMPTY_SLOT, deltas: [{ statId: "ATTACK", value: 7n }] })] });
    act(() => net.deliver({ case: "itemCompareReply", value: reply }, net.sentOf("itemCompareRequest")[0]?.requestId));
    const row = screen.getByRole("tooltip").querySelector(".ui-compare__row");
    expect(row?.querySelector(".ui-compare__delta")?.textContent).toBe("+7");
    expect(row?.getAttribute("data-stat")).toBe("ATTACK");
    expect(row?.getAttribute("data-delta")).toBe("7");
  });
});
