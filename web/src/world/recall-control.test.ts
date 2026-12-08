import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { ChannelKind, ChannelStartedSchema, type ChannelStarted } from "../gen/shj/v1/world_progress_pb";
import type { KnownPayload } from "../net/codec";
import { createRecallControl } from "./recall-control";

function setup(channel: ChannelStarted | null) {
  const sent: string[] = [];
  let ch = channel;
  const control = createRecallControl({
    channel: () => ch,
    send: (p: KnownPayload) => {
      sent.push(p.case);
      return "r";
    },
  });
  return { control, sent, set: (c: ChannelStarted | null) => (ch = c) };
}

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
});
