import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { ErrorCode, ErrorReplySchema } from "../gen/shj/v1/errors_pb";
import { TutorialCommandKind, TutorialCommandReceiptSchema, TutorialFlowState, TutorialHelpListSchema, TutorialMode } from "../gen/shj/v1/world_progress_pb";
import { createFakeAssetNet } from "../state/asset/testing/fake-net";
import { createTutorialCommands } from "./tutorial-commands";

// 教学的单项跳过、重看与帮助列表（P2-B15 接线）：只按信封请求 ID 收回执与列表；进度变化以 TutorialStepUpdate 为准。
const idOf = (net: ReturnType<typeof createFakeAssetNet>, c: "tutorialHelpRequest" | "tutorialReplay" | "tutorialSkipItem", i = 0): string => net.sentOf(c)[i]?.requestId ?? "";
const receipt = (init: Parameters<typeof create<typeof TutorialCommandReceiptSchema>>[1]) => ({ case: "tutorialCommandReceipt", value: create(TutorialCommandReceiptSchema, init) }) as const;

describe("教学命令", () => {
  it("打开帮助：先加载中，收到列表后就绪；状态、能否重看、解锁说明照服务端", () => {
    const net = createFakeAssetNet();
    const c = createTutorialCommands(net);
    c.requestHelp();
    expect(c.get().help.phase).toBe("loading");
    const list = create(TutorialHelpListSchema, {
      entries: [
        { flowId: "tut_forced", titleKey: "loc.t.forced", mode: TutorialMode.FORCED, state: TutorialFlowState.COMPLETED, canReplay: true },
        { flowId: "tut_elite", titleKey: "loc.t.elite", mode: TutorialMode.OPTIONAL, state: TutorialFlowState.LOCKED, unlockHintKey: "loc.t.elite.unlock" },
        { flowId: "tut_cmp", titleKey: "loc.t.cmp", mode: TutorialMode.OPTIONAL, state: TutorialFlowState.IN_PROGRESS },
      ],
    });
    net.deliver({ case: "tutorialHelpList", value: list }, idOf(net, "tutorialHelpRequest"));
    const h = c.get().help;
    expect(h.phase).toBe("ready");
    expect(h.entries).toEqual([
      { flowId: "tut_forced", titleKey: "loc.t.forced", state: "done", canReplay: true },
      { flowId: "tut_elite", titleKey: "loc.t.elite", state: "locked", canReplay: false, lockedReasonKey: "loc.t.elite.unlock" },
      { flowId: "tut_cmp", titleKey: "loc.t.cmp", state: "in_progress", canReplay: false },
    ]);
  });

  it("帮助列表请求出错或结果未知：错误态，可重试", () => {
    const net = createFakeAssetNet();
    const c = createTutorialCommands(net);
    c.requestHelp();
    net.issue({ kind: "unknown", requestId: idOf(net, "tutorialHelpRequest") });
    expect(c.get().help.phase).toBe("error");
    c.requestHelp();
    expect(c.get().help.phase).toBe("loading");
    net.deliver({ case: "error", value: create(ErrorReplySchema, { code: ErrorCode.INVALID_ARGUMENT }) }, idOf(net, "tutorialHelpRequest", 1));
    expect(c.get().help.phase).toBe("error");
  });

  it("重看：发出后记下正在重看的流程；受理后清掉（新的一步另走 TutorialStepUpdate）", () => {
    const net = createFakeAssetNet();
    const c = createTutorialCommands(net);
    c.replay("tut_forced");
    expect(net.sentOf("tutorialReplay")[0]?.payload.value).toMatchObject({ flowId: "tut_forced" });
    expect(c.get().replayingId).toBe("tut_forced");
    net.deliver(receipt({ flowId: "tut_forced", kind: TutorialCommandKind.REPLAY, accepted: true }), idOf(net, "tutorialReplay"));
    expect(c.get().replayingId).toBeNull();
    expect(c.get().lastError).toBeNull();
  });

  it("单项跳过被拒：记下错误码（强制教学回 QUEST_TUTORIAL_SKIP_NOT_ALLOWED）", () => {
    const net = createFakeAssetNet();
    const c = createTutorialCommands(net);
    c.skipItem("tut_forced");
    expect(net.sentOf("tutorialSkipItem")[0]?.payload.value).toMatchObject({ flowId: "tut_forced" });
    expect(c.get().skippingId).toBe("tut_forced");
    net.deliver(receipt({ flowId: "tut_forced", kind: TutorialCommandKind.SKIP_ITEM, accepted: false, errorCode: ErrorCode.QUEST_TUTORIAL_SKIP_NOT_ALLOWED }), idOf(net, "tutorialSkipItem"));
    expect(c.get().skippingId).toBeNull();
    expect(c.get().lastError).toEqual({ flowId: "tut_forced", code: ErrorCode.QUEST_TUTORIAL_SKIP_NOT_ALLOWED });
  });

  it("不是自己发出的请求 ID 不理会；dispose 后不再收", () => {
    const net = createFakeAssetNet();
    const c = createTutorialCommands(net);
    net.deliver({ case: "tutorialHelpList", value: create(TutorialHelpListSchema) }, "other");
    expect(c.get().help.phase).toBe("idle");
    c.requestHelp();
    c.dispose();
    net.deliver({ case: "tutorialHelpList", value: create(TutorialHelpListSchema) }, idOf(net, "tutorialHelpRequest"));
    expect(c.get().help.phase).toBe("loading");
  });
});
