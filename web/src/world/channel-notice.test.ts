// 服务端读条被打断的屏幕提示（总指挥 2026-12-29）：回城与归营符由回城条显示，物品读条与持续观察此前静默。
import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { ChannelInterruptedSchema, ChannelInterruptReason, ChannelKind } from "../gen/shj/v1/world_progress_pb";
import { th } from "../i18n/hud";
import "../i18n/hud";
import { channelInterruptNotice } from "./channel-notice";

const SELF = 7n;
const ev = (kind: ChannelKind, reason: ChannelInterruptReason, entityId = SELF) => create(ChannelInterruptedSchema, { entityId, kind, reason });

describe("读条被打断的屏幕提示", () => {
  it("自己的持续观察、物品读条被打断：按种类与原因写一句", () => {
    expect(channelInterruptNotice(ev(ChannelKind.OBSERVE, ChannelInterruptReason.MOVE), SELF)).toBe(th("loc.ui.hud.channel.interrupted.observe", { reason: th("loc.ui.hud.recall.reason.move") }));
    expect(channelInterruptNotice(ev(ChannelKind.ITEM_USE, ChannelInterruptReason.DAMAGE), SELF)).toBe(th("loc.ui.hud.channel.interrupted.item_use", { reason: th("loc.ui.hud.recall.reason.damage") }));
  });

  it("自己主动取消不提示；回城与归营符由回城条显示，这里不重复；别人的读条不提示", () => {
    expect(channelInterruptNotice(ev(ChannelKind.OBSERVE, ChannelInterruptReason.CANCEL), SELF)).toBeNull();
    expect(channelInterruptNotice(ev(ChannelKind.RECALL, ChannelInterruptReason.DAMAGE), SELF)).toBeNull();
    expect(channelInterruptNotice(ev(ChannelKind.CAMP_TALISMAN, ChannelInterruptReason.MOVE), SELF)).toBeNull();
    expect(channelInterruptNotice(ev(ChannelKind.OBSERVE, ChannelInterruptReason.MOVE, 9n), SELF)).toBeNull();
  });

  it("原因未知时只写被打断", () => {
    expect(channelInterruptNotice(ev(ChannelKind.OBSERVE, ChannelInterruptReason.UNSPECIFIED), SELF)).toBe(th("loc.ui.hud.channel.interrupted_plain"));
  });
});
