import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { ErrorCode, ErrorReplySchema } from "../../gen/shj/v1/errors_pb";
import { InteractReceiptSchema } from "../../gen/shj/v1/world_npc_pb";
import { createFakeAssetNet } from "../../state/asset/testing/fake-net";
import { createInteractCommands } from "./interact-commands";

// P2-S07f 交互：发 InteractRequest，按信封请求 ID 收 InteractReceipt；任务进度以 QuestTrackerUpdate 为准，这里只管按钮状态与拒绝原因。
const idOf = (net: ReturnType<typeof createFakeAssetNet>, i = 0): string => net.sentOf("interactRequest")[i]?.requestId ?? "";
const receipt = (markerId: string, accepted: boolean, errorCode = ErrorCode.UNSPECIFIED) => ({ case: "interactReceipt", value: create(InteractReceiptSchema, { markerId, accepted, errorCode }) }) as const;

describe("交互命令", () => {
  it("发请求带标记 ID，等回执时处理中；受理后回到空闲、没有错误", () => {
    const net = createFakeAssetNet();
    const c = createInteractCommands(net);
    c.interact("int_a");
    expect(net.sentOf("interactRequest")[0]?.payload.value).toMatchObject({ markerId: "int_a" });
    expect(c.get()).toEqual({ pendingMarkerId: "int_a", lastError: null });
    net.deliver(receipt("int_a", true), idOf(net));
    expect(c.get()).toEqual({ pendingMarkerId: null, lastError: null });
  });

  it("被拒带错误码；处理中不重复发；错误回复与结果未知也结束处理中", () => {
    const net = createFakeAssetNet();
    const c = createInteractCommands(net);
    c.interact("int_a");
    c.interact("int_a");
    expect(net.sentOf("interactRequest")).toHaveLength(1);
    net.deliver(receipt("int_a", false, ErrorCode.WORLD_INTERACT_OUT_OF_RANGE), idOf(net));
    expect(c.get()).toEqual({ pendingMarkerId: null, lastError: { markerId: "int_a", code: ErrorCode.WORLD_INTERACT_OUT_OF_RANGE } });
    c.interact("int_b");
    expect(c.get().lastError).toBeNull();
    net.deliver({ case: "error", value: create(ErrorReplySchema, { code: ErrorCode.UNAVAILABLE }) }, idOf(net, 1));
    expect(c.get().lastError).toEqual({ markerId: "int_b", code: ErrorCode.UNAVAILABLE });
    c.interact("int_b");
    net.issue({ kind: "unknown", requestId: idOf(net, 2) });
    expect(c.get().pendingMarkerId).toBeNull();
  });
});
