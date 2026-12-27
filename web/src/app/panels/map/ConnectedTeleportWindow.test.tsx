// @vitest-environment jsdom
import { create } from "@bufbuild/protobuf";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AssetResult, type AssetCommand } from "../../../gen/shj/v1/asset_pb";
import { AssetOperation } from "../../../gen/shj/v1/asset_types_pb";
import { TeleportBlockReason, TeleportDestinationsViewSchema } from "../../../gen/shj/v1/asset_views_pb";
import { ErrorCode, ErrorReplySchema } from "../../../gen/shj/v1/errors_pb";
import { lookupCopy } from "../../../i18n";
import { errorCopyKey } from "../../../i18n/errors";
import { tm } from "../../../i18n/map";
import { sequentialRequestIds } from "../../../net/request-id";
import { createFakeClock } from "../../../net/testing/fake-clock";
import { createAssetSession } from "../../../state/asset";
import { createTeleportStore } from "../../../state/asset/teleport";
import { createFakeAssetNet, type FakeAssetNet } from "../../../state/asset/testing/fake-net";
import { fullView, result, resultPayload, syncPayload } from "../../../state/asset/testing/fixtures";
import { createBufferedTelemetry, type UiTelemetry } from "../../../telemetry/ui-events";
import { ConnectedTeleportWindow } from "./ConnectedTeleportWindow";

afterEach(cleanup);

const NPC = 77n;
const VIEW = create(TeleportDestinationsViewSchema, {
  npcEntityId: NPC,
  destinations: [
    { destinationId: "tp_hs", nameKey: "test.camp.hs", discovered: true, cost: 71n, currencyId: "lingshi", riskId: "huang", blockReason: TeleportBlockReason.NONE },
    { destinationId: "tp_cy", nameKey: "test.camp.cy", discovered: false, cost: 100n, currencyId: "lingshi", riskId: "xuan", blockReason: TeleportBlockReason.NOT_DISCOVERED },
  ],
});

function mount(view: boolean = true, telemetry?: UiTelemetry): { net: FakeAssetNet; onClose: () => void } {
  const net = createFakeAssetNet();
  const session = createAssetSession({ net, clock: createFakeClock(0), requestIds: sequentialRequestIds("a"), clientBuild: "test" });
  session.start();
  net.deliver(syncPayload(fullView()), net.sentOf("assetViewRequest")[0]?.requestId);
  const store = createTeleportStore(net);
  const onClose = vi.fn();
  render(<ConnectedTeleportWindow session={session} store={store} npcEntityId={NPC} inline initial={{ x: 0, y: 0 }} onClose={onClose} telemetry={telemetry} />);
  if (view) act(() => net.deliver({ case: "teleportDestinationsView", value: VIEW }, net.sentOf("teleportDestinationsRequest")[0]?.requestId));
  return { net, onClose };
}

const commands = (net: FakeAssetNet): AssetCommand[] => net.sentOf("assetCommand").map((s) => s.payload.value as AssetCommand);
const confirm = (): HTMLElement => screen.getByRole("dialog", { name: tm("loc.ui.map.teleport.title") });
const pick = (dest: string): void => {
  fireEvent.click(document.querySelector(`[data-dest='${dest}']`) as HTMLElement);
};

describe("区域传送接资产会话（P2-C10）", () => {
  it("打开时带 NPC 向服务端要目的地视图；回来前显示加载中，回来后列出目的地", () => {
    const { net } = mount(false);
    expect(net.sentOf("teleportDestinationsRequest")[0]?.payload.value).toMatchObject({ npcEntityId: NPC });
    expect(screen.queryAllByTestId("teleport-row")).toHaveLength(0);
    act(() => net.deliver({ case: "teleportDestinationsView", value: VIEW }, net.sentOf("teleportDestinationsRequest")[0]?.requestId));
    expect(screen.getAllByTestId("teleport-row")).toHaveLength(2);
  });

  it("视图取失败：错误态，重试重新要", () => {
    const { net } = mount(false);
    act(() => net.deliver({ case: "error", value: create(ErrorReplySchema, { code: ErrorCode.WORLD_NPC_OUT_OF_RANGE }) }, net.sentOf("teleportDestinationsRequest")[0]?.requestId));
    fireEvent.click(screen.getByRole("button", { name: /重试/u }));
    expect(net.sentOf("teleportDestinationsRequest")).toHaveLength(2);
  });

  it("确认传送：命令带目的地、视图里的费用与币种、NPC；连点只发一条；成功后关窗", () => {
    const { net, onClose } = mount();
    pick("tp_hs");
    const ok = within(confirm()).getByRole("button", { name: tm("loc.ui.map.teleport.ok") });
    fireEvent.click(ok);
    fireEvent.click(ok);
    const sent = commands(net);
    expect(sent).toHaveLength(1);
    expect(sent[0]?.operation).toBe(AssetOperation.TELEPORT);
    expect(sent[0]?.body.value).toMatchObject({ destinationId: "tp_hs", expectedPrice: 71n, currencyId: "lingshi", npcEntityId: NPC });
    act(() => net.deliver(resultPayload(result(sent[0]?.requestId ?? "", AssetResult.SUCCESS, { operation: AssetOperation.TELEPORT })), sent[0]?.requestId));
    expect(onClose).toHaveBeenCalled();
  });

  it("被拒：确认框写失败原因并说明未扣灵石；取消关掉确认框回到列表", () => {
    const { net } = mount();
    pick("tp_hs");
    fireEvent.click(within(confirm()).getByRole("button", { name: tm("loc.ui.map.teleport.ok") }));
    const req = commands(net)[0]?.requestId ?? "";
    act(() => net.deliver(resultPayload(result(req, AssetResult.REJECTED, { operation: AssetOperation.TELEPORT, errorCode: ErrorCode.WORLD_IN_COMBAT })), req));
    expect(confirm().textContent).toContain(tm("loc.ui.map.teleport.failed", { reason: lookupCopy(errorCopyKey(ErrorCode.WORLD_IN_COMBAT)) }));
    fireEvent.click(within(confirm()).getByRole("button", { name: /取消/u }));
    expect(screen.queryByRole("dialog", { name: tm("loc.ui.map.teleport.title") })).toBeNull();
  });

  it("费用变了（2182）：重新要目的地视图并显示新费用，不自动重发；玩家再确认才按新费用发", () => {
    const { net } = mount();
    pick("tp_hs");
    fireEvent.click(within(confirm()).getByRole("button", { name: tm("loc.ui.map.teleport.ok") }));
    const req = commands(net)[0]?.requestId ?? "";
    act(() => net.deliver(resultPayload(result(req, AssetResult.REJECTED, { operation: AssetOperation.TELEPORT, errorCode: ErrorCode.TELEPORT_PRICE_CHANGED })), req));
    const asks = net.sentOf("teleportDestinationsRequest");
    expect(asks).toHaveLength(2);
    const repriced = create(TeleportDestinationsViewSchema, { ...VIEW, destinations: VIEW.destinations.map((d) => ({ ...d, cost: d.destinationId === "tp_hs" ? 90n : d.cost })) });
    act(() => net.deliver({ case: "teleportDestinationsView", value: repriced }, asks[1]?.requestId));
    // 不替玩家按新价自动重发：确认框写明费用已变并显示新费用，要玩家再点一次确认。
    expect(commands(net)).toHaveLength(1);
    expect(confirm().textContent).toContain(lookupCopy(errorCopyKey(ErrorCode.TELEPORT_PRICE_CHANGED)));
    expect(confirm().textContent).toContain(tm("loc.ui.map.teleport.cost", { amount: 90 }));
    fireEvent.click(within(confirm()).getByRole("button", { name: /取消/u }));
    pick("tp_hs");
    fireEvent.click(within(confirm()).getByRole("button", { name: tm("loc.ui.map.teleport.ok") }));
    expect(commands(net)).toHaveLength(2);
    expect(commands(net).at(-1)?.body.value).toMatchObject({ destinationId: "tp_hs", expectedPrice: 90n });
  });

  it("未发现的目的地：不出确认框、行里写原因，不发命令", () => {
    const { net } = mount();
    pick("tp_cy");
    expect(screen.queryByRole("dialog", { name: tm("loc.ui.map.teleport.title") })).toBeNull();
    expect(screen.getByTestId("teleport-blocked-reason").textContent).toBe(tm("loc.ui.map.teleport.block.undiscovered"));
    expect(commands(net)).toHaveLength(0);
  });

  it("确认框的决定发 ui.confirm.decided：确认带费用；取消带取消原因", () => {
    const telemetry = createBufferedTelemetry();
    mount(true, telemetry);
    pick("tp_hs");
    fireEvent.click(within(confirm()).getByRole("button", { name: /取消/u }));
    pick("tp_hs");
    fireEvent.click(within(confirm()).getByRole("button", { name: tm("loc.ui.map.teleport.ok") }));
    expect(telemetry.recent().filter((e) => e.name === "ui.confirm.decided")).toEqual([
      { name: "ui.confirm.decided", screen_id: "UI-MAP-003", confirm_type: "teleport", risk_items: "", cost: 71, accepted: false, cancel_reason: "cancel" },
      { name: "ui.confirm.decided", screen_id: "UI-MAP-003", confirm_type: "teleport", risk_items: "", cost: 71, accepted: true },
    ]);
  });
});
