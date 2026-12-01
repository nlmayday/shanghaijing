// @vitest-environment jsdom
import { create } from "@bufbuild/protobuf";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it } from "vitest";
import { ItemDiscardSchema } from "../../gen/shj/v1/asset_commands_pb";
import { AssetResult } from "../../gen/shj/v1/asset_pb";
import { AssetOperation } from "../../gen/shj/v1/asset_types_pb";
import { ErrorCode } from "../../gen/shj/v1/errors_pb";
import { lookupCopy, t } from "../../i18n";
import { errorCopyKey } from "../../i18n/errors";
import { sequentialRequestIds } from "../../net/request-id";
import { createFakeClock } from "../../net/testing/fake-clock";
import { Button } from "../../ui/Button";
import { ConfirmDialog } from "../../ui/ConfirmDialog";
import { assetCommandSpec } from "./command";
import { buttonStateOf, commandControl, dialogStateOf } from "./control";
import { useAssetCommand } from "./react";
import { createAssetSession, type AssetSession } from "./session";
import { createFakeAssetNet, type FakeAssetNet } from "./testing/fake-net";
import { fullView, rejected, result, resultPayload, sync, syncPayload, instance } from "./testing/fixtures";

afterEach(cleanup);

const spec = (itemId = "eq-1") =>
  assetCommandSpec(`discard:${itemId}`, AssetOperation.ITEM_DISCARD, [itemId], { case: "itemDiscard", value: create(ItemDiscardSchema, { itemId, amount: 1n }) });

function setup(): { net: FakeAssetNet; session: AssetSession } {
  const net = createFakeAssetNet();
  const session = createAssetSession({ net, clock: createFakeClock(0), requestIds: sequentialRequestIds("a"), clientBuild: "test" });
  session.start();
  net.deliver(syncPayload(fullView()), net.sentOf("assetViewRequest")[0]?.requestId);
  return { net, session };
}

function DiscardButton({ session, itemId }: { readonly session: AssetSession; readonly itemId?: string }): ReactElement {
  const cmd = useAssetCommand(session, spec(itemId));
  return <Button label="丢弃" {...cmd.button} onPress={cmd.submit} />;
}

function DiscardDialog({ session }: { readonly session: AssetSession }): ReactElement {
  const cmd = useAssetCommand(session, spec());
  return (
    <ConfirmDialog title="丢弃" {...cmd.dialog} onConfirm={cmd.submit} onCancel={() => undefined}>
      <span>body</span>
    </ConfirmDialog>
  );
}

describe("命令表 → 控件状态", () => {
  it("没有命令时可执行；进行中、查询中、成功、被拒、可重试、最终失败各有对应外观", () => {
    const { net, session } = setup();
    const control = () => commandControl(session.get(), spec(), session.isTargetBusy);
    expect(control()).toEqual({ kind: "idle" });
    session.submit(spec());
    expect(control()).toEqual({ kind: "pending" });
    expect(buttonStateOf(control())).toEqual({ state: "pending" });
    net.deliver(resultPayload(result("a-1", AssetResult.UNKNOWN, { errorCode: ErrorCode.TIMEOUT })), "a-1");
    expect(control()).toEqual({ kind: "querying" });
    expect(buttonStateOf(control())).toEqual({ state: "disabled", disabledReason: t("loc.ui.confirm.querying") });
    expect(dialogStateOf(control())).toEqual({ state: "querying" });
    net.deliver(resultPayload(rejected("a-1", ErrorCode.ASSET_ITEM_LOCKED)));
    expect(buttonStateOf(control())).toEqual({ state: "error", errorText: lookupCopy(errorCopyKey(ErrorCode.ASSET_ITEM_LOCKED)) });
    session.submit(spec());
    net.deliver(resultPayload(result("a-2", AssetResult.FAILED_RETRYABLE, { errorCode: ErrorCode.ASSET_LOCK_TIMEOUT })));
    expect(control()).toEqual({ kind: "error", code: ErrorCode.ASSET_LOCK_TIMEOUT, retrySameId: true });
    session.submit(spec());
    net.deliver(resultPayload(result("a-2", AssetResult.SUCCESS)));
    expect(dialogStateOf(control())).toEqual({ state: "success" });
  });

  it("对象被别的命令占用时禁用并说明原因", () => {
    const { net, session } = setup();
    net.deliver(syncPayload(sync({ full: false, items: [instance("eq-1", { version: 2n, pendingRequestId: "x" })] })));
    expect(buttonStateOf(commandControl(session.get(), spec(), session.isTargetBusy))).toEqual({
      state: "disabled",
      disabledReason: lookupCopy(errorCopyKey(ErrorCode.ASSET_PENDING)),
    });
  });
});

describe("断线（DEC-2026-162）", () => {
  it("断线与重连期间资产按钮禁用，写“连接恢复后再操作”", () => {
    const { net, session } = setup();
    net.setStatus("reconnecting");
    expect(buttonStateOf(commandControl(session.get(), spec(), session.isTargetBusy))).toEqual({ state: "disabled", disabledReason: t("loc.ui.asset.offline") });
    net.setStatus("online");
    expect(buttonStateOf(commandControl(session.get(), spec(), session.isTargetBusy))).toEqual({ state: "disabled", disabledReason: t("loc.ui.asset.offline") });
  });
});

describe("通用资产命令按钮", () => {
  it("等待期间同一按钮连点 100 次只发一条命令", () => {
    const { net, session } = setup();
    render(<DiscardButton session={session} />);
    const button = screen.getByRole("button");
    for (let i = 0; i < 100; i += 1) fireEvent.click(button);
    expect(net.sentOf("assetCommand")).toHaveLength(1);
    expect(button.dataset["state"]).toBe("pending");
  });

  it("结果到达后按钮跟着切换：被拒显示原因，可重试沿用原 request_id", () => {
    const { net, session } = setup();
    render(<DiscardButton session={session} />);
    fireEvent.click(screen.getByRole("button"));
    act(() => net.deliver(resultPayload(result("a-1", AssetResult.FAILED_RETRYABLE, { errorCode: ErrorCode.ASSET_LOCK_TIMEOUT }))));
    expect(screen.getByRole("alert").textContent).toBe(lookupCopy(errorCopyKey(ErrorCode.ASSET_LOCK_TIMEOUT)));
    fireEvent.click(screen.getByRole("button"));
    expect(net.sentOf("assetCommand").map((s) => s.requestId)).toEqual(["a-1", "a-1"]);
  });

  it("确认框：查询中确认按钮不可用，查到结果前不能再提交", () => {
    const { net, session } = setup();
    render(<DiscardDialog session={session} />);
    const confirm = () => screen.getByRole("button", { name: t("loc.ui.common.confirm") });
    fireEvent.click(confirm());
    act(() => net.issue({ kind: "unknown", requestId: "a-1" }));
    expect(screen.getByRole("dialog").dataset["state"]).toBe("querying");
    for (let i = 0; i < 100; i += 1) fireEvent.click(confirm());
    expect(net.sentOf("assetCommand")).toHaveLength(1);
  });
});
