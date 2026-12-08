// 后端处理函数还没登记时（P2-B04 部署后、B05/B08/B10 接通前）：资产命令先收到待处理视图，再收到带 pending_cleared 的
// FAILED_FINAL NOT_IMPLEMENTED。界面要显示正常的错误文案，按钮不能卡在“处理中”，待处理标记要清掉。
// 视图里没建的容器以容量 0、空 ID 列出，多个这样的容器不能互相覆盖。
import { describe, expect, it } from "vitest";
import { AssetResult } from "../../gen/shj/v1/asset_pb";
import { AssetOperation, ContainerKind } from "../../gen/shj/v1/asset_types_pb";
import { ErrorCode } from "../../gen/shj/v1/errors_pb";
import { sequentialRequestIds } from "../../net/request-id";
import { createFakeClock } from "../../net/testing/fake-clock";
import { buttonStateOf, commandControl } from "./control";
import { sortSpec } from "./inventory-commands";
import { createAssetSession } from "./session";
import { createFakeAssetNet } from "./testing/fake-net";
import { container, fullView, mark, result, resultPayload, sync, syncPayload, wallet } from "./testing/fixtures";
import { applyAssetViewSync, containerOf, EMPTY_ASSETS } from "./view";

describe("NOT_IMPLEMENTED 的终态", () => {
  it("先收到待处理视图，再收到带 pending_cleared 的最终失败：按钮显示“尚未开放”文案，待处理标记清除", () => {
    const net = createFakeAssetNet();
    const session = createAssetSession({ net, clock: createFakeClock(0), requestIds: sequentialRequestIds("a"), clientBuild: "test" });
    session.start();
    net.deliver(syncPayload(fullView()), net.sentOf("assetViewRequest")[0]?.requestId);
    const spec = sortSpec(ContainerKind.BAG, "bag", 1n);
    expect(session.submit(spec)).toBe("sent");
    // 受理即回“处理中”：一条带待处理标记的增量视图（信封请求 ID 是命令的 request_id）
    net.deliver(syncPayload(sync({ full: false, pending: [mark("a-1", AssetOperation.CONTAINER_SORT, ["bag"])] })), "a-1");
    expect(buttonStateOf(commandControl(session.get(), spec)).state).toBe("pending");
    // 终态
    const cleared = sync({ full: false, pendingCleared: ["a-1"] });
    net.deliver(resultPayload(result("a-1", AssetResult.FAILED_FINAL, { operation: AssetOperation.CONTAINER_SORT, errorCode: ErrorCode.NOT_IMPLEMENTED, views: cleared })), "a-1");
    const button = buttonStateOf(commandControl(session.get(), spec));
    expect(button).toEqual({ state: "error", errorText: "该功能尚未开放。未发生资产变化。" });
    expect(session.get().assets.pendingMarks.size).toBe(0);
    expect(session.isTargetBusy("bag")).toBe(false);
    expect(session.get().commands.get(spec.key)?.phase).toBe("failed");
  });
});

describe("没建的容器（容量 0、空 ID）", () => {
  it("多个空 ID 的容器按种类各自保留，不互相覆盖", () => {
    const s = applyAssetViewSync(
      EMPTY_ASSETS,
      sync({
        full: true,
        containers: [
          container(ContainerKind.BAG, "", 0, []),
          container(ContainerKind.EQUIPPED, "", 0, []),
          container(ContainerKind.CHAR_WAREHOUSE, "", 0, []),
          container(ContainerKind.ACCOUNT_WAREHOUSE, "", 0, []),
        ],
        wallets: [wallet("lingshi", 0n)],
      }),
    );
    expect(containerOf(s, ContainerKind.BAG)?.capacity).toBe(0);
    expect(containerOf(s, ContainerKind.EQUIPPED)).not.toBeNull();
    expect(containerOf(s, ContainerKind.CHAR_WAREHOUSE)).not.toBeNull();
    expect(containerOf(s, ContainerKind.ACCOUNT_WAREHOUSE)).not.toBeNull();
  });

  it("增量里同一种类的空 ID 容器覆盖原来那个，不多出一个", () => {
    const base = applyAssetViewSync(EMPTY_ASSETS, sync({ full: true, containers: [container(ContainerKind.BAG, "", 0, [])] }));
    const next = applyAssetViewSync(base, sync({ full: false, containers: [container(ContainerKind.BAG, "", 0, [], 2n)] }));
    expect(next.containers.size).toBe(1);
  });
});
