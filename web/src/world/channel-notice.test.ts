// 服务端读条被打断的屏幕提示（总指挥 2026-12-29）：回城与归营符由回城条显示，物品读条与持续观察此前静默。
import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { ChannelCompletedSchema, ChannelInterruptedSchema, ChannelInterruptReason, ChannelKind } from "../gen/shj/v1/world_progress_pb";
import { th } from "../i18n/hud";
import "../i18n/hud";
import { channelCompleteNotice, channelInterruptNotice } from "./channel-notice";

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

// 总指挥 2026-12-29：回城读完落地后屏幕中间提示“已回城”，归营符也一样（实跑时读条条读完直接消失，没有落地提示）。
describe("回城与归营符读完的屏幕提示", () => {
  const SELF = 7n;
  const done = (kind: ChannelKind, entityId = SELF) => create(ChannelCompletedSchema, { entityId, channelId: 1n, kind });

  it("自己的回城、归营符读完：按成功样式提示已回城", () => {
    // 实机截图（2026-12-29）里它按“注意”黄框弹出；落地成功用“成功”样式。
    const arrived = { text: th("loc.ui.hud.recall.arrived"), kind: "success" };
    expect(channelCompleteNotice(done(ChannelKind.RECALL), SELF)).toEqual(arrived);
    expect(channelCompleteNotice(done(ChannelKind.CAMP_TALISMAN), SELF)).toEqual(arrived);
  });

  it("别人的回城、自己的物品读条与持续观察读完都不提示（物品结果另有回执）", () => {
    expect(channelCompleteNotice(done(ChannelKind.RECALL, 8n), SELF)).toBeNull();
    expect(channelCompleteNotice(done(ChannelKind.ITEM_USE), SELF)).toBeNull();
    expect(channelCompleteNotice(done(ChannelKind.OBSERVE), SELF)).toBeNull();
  });
});
