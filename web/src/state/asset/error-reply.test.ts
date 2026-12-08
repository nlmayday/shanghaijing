// 服务端用 ErrorReply 回资产请求（信封带请求 ID）：开发机联调实测，重连后世界重新进入之前发出的整份视图请求与
// 结果查询都回 WORLD_NOT_IN_MAP，之后再无下文，资产层一直停在“重新同步中”。命令本身也可能这样被拒（未受理）。
// 要求：视图请求与查询过一个请求超时后再发；命令按“未受理、可用原 request_id 重发”处理，按钮不卡在“处理中”。
import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { AssetQueryStatus, AssetResult, AssetResultQueryReplySchema } from "../../gen/shj/v1/asset_pb";
import { ContainerKind } from "../../gen/shj/v1/asset_types_pb";
import { ErrorCode, ErrorReplySchema } from "../../gen/shj/v1/errors_pb";
import type { KnownPayload } from "../../net";
import { sequentialRequestIds } from "../../net/request-id";
import { createFakeClock } from "../../net/testing/fake-clock";
import { claimSpec } from "./inventory-commands";
import { createAssetSession } from "./session";
import { createFakeAssetNet, TEST_NET_PARAMS } from "./testing/fake-net";
import { fullView, result, syncPayload, worldSnapshotPayload } from "./testing/fixtures";

const notInMap = (): KnownPayload => ({ case: "error", value: create(ErrorReplySchema, { code: ErrorCode.WORLD_NOT_IN_MAP }) });

function setup() {
  const net = createFakeAssetNet();
  const clock = createFakeClock(0);
  const session = createAssetSession({ net, clock, requestIds: sequentialRequestIds("a"), clientBuild: "test" });
  session.start();
  net.deliver(syncPayload(fullView()), net.sentOf("assetViewRequest")[0]?.requestId);
  return { net, clock, session };
}

describe("资产请求收到 ErrorReply", () => {
  it("重连后整份视图请求与未决命令查询回 WORLD_NOT_IN_MAP：过一个请求超时后重发，都回来后放开", () => {
    const { net, clock, session } = setup();
    const spec = claimSpec([]);
    session.submit(spec);
    net.setStatus("reconnecting");
    net.setStatus("online");
    net.deliver(worldSnapshotPayload());
    const view = net.sentOf("assetViewRequest")[1];
    const query = net.sentOf("assetResultQuery")[0];
    net.deliver(notInMap(), view?.requestId);
    net.deliver(notInMap(), query?.requestId);
    expect(session.get().link).toBe("resyncing");
    clock.advance(TEST_NET_PARAMS.requestTimeoutMs);
    expect(net.sentOf("assetViewRequest")).toHaveLength(3);
    expect(net.sentOf("assetResultQuery")).toHaveLength(2);
    net.deliver(syncPayload(fullView()), net.sentOf("assetViewRequest")[2]?.requestId);
    const found = create(AssetResultQueryReplySchema, { requestId: "a-1", status: AssetQueryStatus.FOUND, result: result("a-1", AssetResult.FAILED_FINAL, { errorCode: ErrorCode.NOT_IMPLEMENTED }) });
    net.deliver({ case: "assetResultQueryReply", value: found }, net.sentOf("assetResultQuery")[1]?.requestId);
    expect(session.get().link).toBe("online");
    expect(session.get().commands.get(spec.key)?.phase).toBe("failed");
  });

  it("命令本身回 ErrorReply（未受理）：可用原 request_id 重发，按钮不停在处理中", () => {
    const { net, session } = setup();
    const spec = claimSpec([]);
    session.submit(spec);
    net.deliver(notInMap(), "a-1");
    expect(session.get().commands.get(spec.key)).toMatchObject({ phase: "retryable", errorCode: ErrorCode.WORLD_NOT_IN_MAP });
    expect(session.submit(spec)).toBe("resent");
    expect(net.sentOf("assetCommand").map((s) => s.requestId)).toEqual(["a-1", "a-1"]);
  });

  it("容器种类无关：整份视图请求出错时旧视图保留", () => {
    const { net, session } = setup();
    net.setStatus("reconnecting");
    net.setStatus("online");
    net.deliver(worldSnapshotPayload());
    net.deliver(notInMap(), net.sentOf("assetViewRequest")[1]?.requestId);
    expect(session.get().assets.containers.size).toBeGreaterThan(0);
    expect([...session.get().assets.containers.values()].some((c) => c.kind === ContainerKind.BAG)).toBe(true);
  });
});
