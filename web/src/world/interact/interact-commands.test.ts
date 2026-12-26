import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { ErrorCode, ErrorReplySchema } from "../../gen/shj/v1/errors_pb";
import { InteractGroupProgressSchema, InteractReceiptSchema } from "../../gen/shj/v1/world_npc_pb";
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
    expect(c.get()).toMatchObject({ pendingMarkerId: "int_a", lastError: null });
    net.deliver(receipt("int_a", true), idOf(net));
    expect(c.get()).toMatchObject({ pendingMarkerId: null, lastError: null });
  });

  it("被拒带错误码；处理中不重复发；错误回复与结果未知也结束处理中", () => {
    const net = createFakeAssetNet();
    const c = createInteractCommands(net);
    c.interact("int_a");
    c.interact("int_a");
    expect(net.sentOf("interactRequest")).toHaveLength(1);
    net.deliver(receipt("int_a", false, ErrorCode.WORLD_INTERACT_OUT_OF_RANGE), idOf(net));
    expect(c.get()).toMatchObject({ pendingMarkerId: null, lastError: { markerId: "int_a", code: ErrorCode.WORLD_INTERACT_OUT_OF_RANGE } });
    c.interact("int_b");
    expect(c.get().lastError).toBeNull();
    net.deliver({ case: "error", value: create(ErrorReplySchema, { code: ErrorCode.UNAVAILABLE }) }, idOf(net, 1));
    expect(c.get().lastError).toEqual({ markerId: "int_b", code: ErrorCode.UNAVAILABLE });
    c.interact("int_b");
    net.issue({ kind: "unknown", requestId: idOf(net, 2) });
    expect(c.get().pendingMarkerId).toBeNull();
  });

  // P2-A19 按顺序交互组：回执带 group 时记下这一组已按顺序完成的交互点；顺序错误重置时清空并给一次提示；
  // REFUSE 模式回 WORLD_INTERACT_WRONG_ORDER，已完成的保留。中间步骤只在地图循环里，换图或断线后服务端清空，客户端跟着清空。
  const groupReceipt = (markerId: string, accepted: boolean, group: { groupId: string; doneMarkerIds: string[]; orderReset?: boolean; completed?: boolean }, errorCode = ErrorCode.UNSPECIFIED) =>
    ({ case: "interactReceipt", value: create(InteractReceiptSchema, { markerId, accepted, errorCode, group: create(InteractGroupProgressSchema, group) }) }) as const;

  it("交互组：记下已完成的交互点；顺序错误重置时清空并记一次重置；拒绝时保留；完成时标记完成", () => {
    const net = createFakeAssetNet();
    const c = createInteractCommands(net);
    c.interact("g_1");
    net.deliver(groupReceipt("g_1", true, { groupId: "grp", doneMarkerIds: ["g_1"] }), idOf(net));
    expect(c.get().groups.get("grp")).toEqual({ doneMarkerIds: ["g_1"], completed: false });
    expect(c.get().lastReset).toBeNull();
    c.interact("g_3");
    net.deliver(groupReceipt("g_3", false, { groupId: "grp", doneMarkerIds: ["g_1"] }, ErrorCode.WORLD_INTERACT_WRONG_ORDER), idOf(net, 1));
    expect(c.get().groups.get("grp")?.doneMarkerIds).toEqual(["g_1"]);
    expect(c.get().lastError?.code).toBe(ErrorCode.WORLD_INTERACT_WRONG_ORDER);
    c.interact("g_3");
    net.deliver(groupReceipt("g_3", true, { groupId: "grp", doneMarkerIds: [], orderReset: true }), idOf(net, 2));
    expect(c.get().groups.get("grp")).toEqual({ doneMarkerIds: [], completed: false });
    const reset = c.get().lastReset;
    expect(reset).toEqual({ groupId: "grp", markerId: "g_3" });
    c.interact("g_1");
    net.deliver(groupReceipt("g_1", true, { groupId: "grp", doneMarkerIds: ["g_1", "g_2", "g_3"], completed: true }), idOf(net, 3));
    expect(c.get().groups.get("grp")).toEqual({ doneMarkerIds: ["g_1", "g_2", "g_3"], completed: true });
    expect(c.get().lastReset).toBe(reset);
  });

  it("交互组进度可清空（换图、断线重连后服务端的中间步骤已清空）", () => {
    const net = createFakeAssetNet();
    const c = createInteractCommands(net);
    c.interact("g_1");
    net.deliver(groupReceipt("g_1", true, { groupId: "grp", doneMarkerIds: ["g_1"] }), idOf(net));
    c.clearGroups();
    expect(c.get().groups.size).toBe(0);
  });
});
