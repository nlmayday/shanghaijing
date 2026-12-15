// @vitest-environment jsdom
// 接到资产会话的任务窗口（P2-C08，B13）：日志取世界状态的任务视图；放弃走 QUEST_ABANDON 资产命令，被拒写服务端错误码对应的文案。
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AssetResult } from "../../../gen/shj/v1/asset_pb";
import { AssetOperation } from "../../../gen/shj/v1/asset_types_pb";
import { ErrorCode } from "../../../gen/shj/v1/errors_pb";
import { lookupCopy } from "../../../i18n";
import { errorCopyKey } from "../../../i18n/errors";
import { tq } from "../../../i18n/quest";
import { sequentialRequestIds } from "../../../net/request-id";
import { createFakeClock } from "../../../net/testing/fake-clock";
import { createAssetSession } from "../../../state/asset";
import { createFakeAssetNet } from "../../../state/asset/testing/fake-net";
import { result, resultPayload, sync, syncPayload } from "../../../state/asset/testing/fixtures";
import { ConnectedQuestWindow } from "./ConnectedQuestWindow";
import type { QuestLogView } from "./quest-model";
import { quest } from "./test-helpers";

afterEach(cleanup);

const LOG: QuestLogView = { entries: [quest("m1", { type: "main", rewards: [] }), quest("s1", { type: "side", rewards: [] })], trackLimit: 8 };

function setup(log: QuestLogView = LOG) {
  const net = createFakeAssetNet();
  const session = createAssetSession({ net, clock: createFakeClock(0), requestIds: sequentialRequestIds("a"), clientBuild: "test" });
  session.start();
  act(() => net.deliver(syncPayload(sync({ full: true, configHash: "cfg-1" })), net.sentOf("assetViewRequest")[0]?.requestId));
  render(<ConnectedQuestWindow session={session} log={log} inline initial={{ x: 0, y: 0 }} onClose={vi.fn()} />);
  return { net };
}

const win = (): HTMLElement => screen.getByRole("dialog", { name: tq("loc.ui.quest.title") });
const detail = (): HTMLElement => win().querySelector("[data-screen='UI-QUEST-002']") as HTMLElement;

function openSideDetail(): void {
  fireEvent.click(screen.getByRole("tab", { name: new RegExp(tq("loc.ui.quest.tab.side"), "u") }));
  fireEvent.click(within(win().querySelector("[data-quest-id='s1']") as HTMLElement).getByRole("button"));
}

describe("ConnectedQuestWindow", () => {
  it("没有任务时显示空状态", () => {
    setup({ entries: [], trackLimit: 8 });
    expect(win().textContent).toContain(tq("loc.ui.quest.empty"));
  });

  it("支线放弃确认后发 QUEST_ABANDON，带任务 ID；追踪按钮不出现", () => {
    const { net } = setup();
    openSideDetail();
    expect(within(detail()).queryByRole("button", { name: tq("loc.ui.quest.track") })).toBeNull();
    fireEvent.click(within(detail()).getByRole("button", { name: tq("loc.ui.quest.abandon") }));
    const confirm = screen.getByRole("dialog", { name: tq("loc.ui.quest.abandon_confirm.title") });
    fireEvent.click(within(confirm).getByRole("button", { name: tq("loc.ui.quest.abandon") }));
    const sent = net.sentOf("assetCommand")[0];
    expect(sent?.payload.value).toMatchObject({ operation: AssetOperation.QUEST_ABANDON, body: { case: "questAbandon", value: { questId: "s1" } } });
  });

  it("放弃被拒：详情里写错误码对应的文案", () => {
    const { net } = setup();
    openSideDetail();
    fireEvent.click(within(detail()).getByRole("button", { name: tq("loc.ui.quest.abandon") }));
    fireEvent.click(within(screen.getByRole("dialog", { name: tq("loc.ui.quest.abandon_confirm.title") })).getByRole("button", { name: tq("loc.ui.quest.abandon") }));
    const sent = net.sentOf("assetCommand")[0];
    act(() => net.deliver(resultPayload(result(sent!.requestId, AssetResult.REJECTED, { operation: AssetOperation.QUEST_ABANDON, errorCode: ErrorCode.QUEST_NOT_ACTIVE })), sent!.requestId));
    expect(within(detail()).getByRole("alert").textContent).toContain(lookupCopy(errorCopyKey(ErrorCode.QUEST_NOT_ACTIVE)));
  });
});
