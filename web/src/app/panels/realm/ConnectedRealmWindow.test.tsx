// @vitest-environment jsdom
// 接到资产会话的境界窗口（P2-C06，B09）：境界页取世界状态的修为与节点；突破走资产命令，被拒写服务端错误码对应的文案。
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AssetResult } from "../../../gen/shj/v1/asset_pb";
import { AssetOperation } from "../../../gen/shj/v1/asset_types_pb";
import { ErrorCode } from "../../../gen/shj/v1/errors_pb";
import { lookupCopy } from "../../../i18n";
import { errorCopyKey } from "../../../i18n/errors";
import { tr } from "../../../i18n/realm-panel";
import { sequentialRequestIds } from "../../../net/request-id";
import { createFakeClock } from "../../../net/testing/fake-clock";
import { createAssetSession } from "../../../state/asset";
import { createFakeAssetNet } from "../../../state/asset/testing/fake-net";
import { result, resultPayload, sync, syncPayload } from "../../../state/asset/testing/fixtures";
import { ConnectedRealmWindow, type RealmLive } from "./ConnectedRealmWindow";

afterEach(cleanup);

const LIVE: RealmLive = {
  realmNode: 4,
  cultivation: { current: 1000, required: 1000, breakthroughReady: true, nodeNameKey: "", breakthroughEnabled: true, nextUnlockIds: ["qmj_a3"], full: true },
  inCombat: false,
  inSafeZone: true,
  lastNodeUp: null,
};

function setup(live: RealmLive = LIVE) {
  const net = createFakeAssetNet();
  const session = createAssetSession({ net, clock: createFakeClock(0), requestIds: sequentialRequestIds("a"), clientBuild: "test" });
  session.start();
  act(() => net.deliver(syncPayload(sync({ full: true, configHash: "cfg-1" })), net.sentOf("assetViewRequest")[0]?.requestId));
  const view = render(<ConnectedRealmWindow session={session} live={live} attrs={[]} skillName={(id) => `技:${id}`} attrLabel={(id) => id} inline initial={{ x: 0, y: 0 }} onClose={vi.fn()} />);
  return { net, view };
}

describe("ConnectedRealmWindow", () => {
  it("境界页：当前节点、下一节点解锁（技能名）、突破入口是正式按钮（不标临时入口，总指挥 2026-12-16）", () => {
    setup();
    expect(screen.getByTestId("realm-next").textContent).toContain("技:qmj_a3");
    expect(within(screen.getByTestId("realm-breakthrough")).getByRole("button", { name: tr("loc.ui.realm.breakthrough") })).toBeTruthy();
  });

  it("没有修为状态时加载中", () => {
    setup({ ...LIVE, cultivation: null });
    expect(screen.queryByTestId("realm-current")).toBeNull();
  });

  it("按突破发 REALM_BREAKTHROUGH，目标为下一节点；被拒时在入口写错误码文案", () => {
    const { net } = setup();
    fireEvent.click(within(screen.getByTestId("realm-breakthrough")).getByRole("button"));
    const sent = net.sentOf("assetCommand")[0];
    expect(sent?.payload.value).toMatchObject({ operation: AssetOperation.REALM_BREAKTHROUGH, body: { case: "realmBreakthrough", value: { targetNode: 5 } } });
    act(() => net.deliver(resultPayload(result(sent!.requestId, AssetResult.REJECTED, { operation: AssetOperation.REALM_BREAKTHROUGH, errorCode: ErrorCode.REALM_CULTIVATION_INSUFFICIENT })), sent!.requestId));
    expect(screen.getByTestId("realm-breakthrough").textContent).toContain(lookupCopy(errorCopyKey(ErrorCode.REALM_CULTIVATION_INSUFFICIENT)));
    expect(errorCopyKey(ErrorCode.REALM_CULTIVATION_INSUFFICIENT)).toBe("loc.err.realm_cultivation_insufficient");
  });

  it("节点提升：显示提升提示（解锁技能名），可关闭", () => {
    setup({ ...LIVE, realmNode: 5, lastNodeUp: { fromNode: 4, toNode: 5, unlockIds: ["qmj_a3"], nameKey: "", tick: 9 } });
    expect(screen.getByTestId("realm-node-up").textContent).toContain("技:qmj_a3");
    fireEvent.click(within(screen.getByTestId("realm-node-up")).getByRole("button"));
    expect(screen.queryByTestId("realm-node-up")).toBeNull();
  });
});
