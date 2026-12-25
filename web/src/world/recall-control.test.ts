import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { EnvelopeSchema } from "../gen/shj/v1/common_pb";
import { ErrorCode } from "../gen/shj/v1/errors_pb";
import { ChannelKind, ChannelStartedSchema, type ChannelStarted } from "../gen/shj/v1/world_progress_pb";
import type { DownlinkMessage } from "../net";
import type { KnownPayload } from "../net/codec";
import { createRecallControl } from "./recall-control";

function setup(channel: ChannelStarted | null, recallKeys?: () => readonly string[]) {
  const sent: string[] = [];
  const errors: number[] = [];
  const listeners: ((m: DownlinkMessage) => void)[] = [];
  let ch = channel;
  const control = createRecallControl({
    channel: () => ch,
    send: (p: KnownPayload) => {
      sent.push(p.case);
      return `r${sent.length}`;
    },
    subscribeDownlink: (l) => {
      listeners.push(l);
      return () => listeners.splice(listeners.indexOf(l), 1);
    },
    onError: (code) => errors.push(code),
    ...(recallKeys === undefined ? {} : { recallKeys }),
  });
  const deliver = (m: DownlinkMessage): void => listeners.forEach((l) => l(m));
  return { control, sent, errors, deliver, listeners, set: (c: ChannelStarted | null) => (ch = c) };
}

const errorMsg = (requestId: string, code: ErrorCode): DownlinkMessage => ({
  kind: "response",
  requestId,
  envelope: create(EnvelopeSchema, { payload: { case: "error", value: { code, detail: "", fieldPaths: [] } } }) as unknown as DownlinkMessage["envelope"],
});

const recalling = create(ChannelStartedSchema, { kind: ChannelKind.RECALL, channelId: 1n });

describe("回城键与按钮（P2-C10）", () => {
  it("没在读条：回城键发开始（109），Esc 不收", () => {
    const s = setup(null);
    expect(s.control.key("KeyH")).toBe(true);
    expect(s.control.key("Escape")).toBe(false);
    expect(s.sent).toEqual(["recallStart"]);
  });

  it("回城读条中：回城键与 Esc 都发取消（110）", () => {
    const s = setup(recalling);
    expect(s.control.key("KeyH")).toBe(true);
    expect(s.control.key("Escape")).toBe(true);
    expect(s.sent).toEqual(["recallCancel", "recallCancel"]);
  });

  it("别的键不收；物品读条不算回城读条", () => {
    const s = setup(create(ChannelStartedSchema, { kind: ChannelKind.ITEM_USE }));
    expect(s.control.key("KeyW")).toBe(false);
    expect(s.control.key("Escape")).toBe(false);
    expect(s.sent).toEqual([]);
  });

  it("HUD 按钮：按当前状态开始或取消", () => {
    const s = setup(null);
    s.control.toggle();
    s.set(recalling);
    s.control.toggle();
    expect(s.sent).toEqual(["recallStart", "recallCancel"]);
  });

  it("服务端拒绝自己发的回城（城内 1054 等）：报出错误码；别人的请求的错误不报；释放后不再收", () => {
    const s = setup(null);
    s.control.key("KeyH");
    s.deliver(errorMsg("other", ErrorCode.CHANNEL_INTERRUPTED));
    s.deliver(errorMsg("r1", ErrorCode.RECALL_ALREADY_IN_TOWN));
    s.deliver(errorMsg("r1", ErrorCode.RECALL_ALREADY_IN_TOWN));
    expect(s.errors).toEqual([ErrorCode.RECALL_ALREADY_IN_TOWN]);
    s.control.dispose();
    expect(s.listeners).toHaveLength(0);
  });
});

describe("改键（UI-SET-002）", () => {
  it("每次按键取当前回城键：改成 G 后按 G 开始回城，按 H 不收", () => {
    let keys: readonly string[] = ["KeyH"];
    const h = setup(null, () => keys);
    keys = ["KeyG"];
    expect(h.control.key("KeyH")).toBe(false);
    expect(h.control.key("KeyG")).toBe(true);
    expect(h.sent).toEqual(["recallStart"]);
  });
});

