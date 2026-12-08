// 重连后等世界重新进入再同步（后端 2026-12-08 答复：WORLD_NOT_IN_MAP 本身就是“未就绪”，进图前角色不属于任何地图循环，
// 请在收到进图快照之后再发视图请求和结果查询）。首次进入时会话本就在进图快照之后创建，start 时立即同步。
import { describe, expect, it } from "vitest";
import { sequentialRequestIds } from "../../net/request-id";
import { createFakeClock } from "../../net/testing/fake-clock";
import { claimSpec } from "./inventory-commands";
import { createAssetSession } from "./session";
import { createFakeAssetNet } from "./testing/fake-net";
import { fullView, syncPayload, worldSnapshotPayload } from "./testing/fixtures";

function setup() {
  const net = createFakeAssetNet();
  const session = createAssetSession({ net, clock: createFakeClock(0), requestIds: sequentialRequestIds("a"), clientBuild: "test" });
  session.start();
  net.deliver(syncPayload(fullView()), net.sentOf("assetViewRequest")[0]?.requestId);
  return { net, session };
}

describe("资产会话：重连后等进图快照再同步", () => {
  it("重新上线但还没收到进图快照：不发视图请求和查询，保持重新同步中、命令不可发", () => {
    const { net, session } = setup();
    session.submit(claimSpec([]));
    net.setStatus("reconnecting");
    net.setStatus("online");
    expect(net.sentOf("assetViewRequest")).toHaveLength(1);
    expect(net.sentOf("assetResultQuery")).toHaveLength(0);
    expect(session.get().link).toBe("resyncing");
    expect(session.submit(claimSpec([]))).toBe("blocked-offline");
  });

  it("收到进图快照后发整份视图请求并查询未决命令", () => {
    const { net, session } = setup();
    session.submit(claimSpec([]));
    net.setStatus("reconnecting");
    net.setStatus("online");
    net.deliver(worldSnapshotPayload());
    expect(net.sentOf("assetViewRequest")).toHaveLength(2);
    expect(net.sentOf("assetResultQuery").map((q) => q.requestId)).toHaveLength(1);
  });

  it("没有掉线时收到的进图快照（例如换图）不触发重新同步", () => {
    const { net } = setup();
    net.deliver(worldSnapshotPayload());
    expect(net.sentOf("assetViewRequest")).toHaveLength(1);
  });
});
