import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { ChannelInterruptReason, ChannelKind, ChannelStartedSchema } from "../gen/shj/v1/world_progress_pb";
import { recallViewOf, type RecallSource } from "./recall-view";

// 服务端此刻 1_000_000，本地此刻 5_000：本地 = 服务端 − 995_000。
const SERVER_NOW = 1_000_000;
const LOCAL_NOW = 5_000;
const TICK = 500;
const HZ = 20;
const idle: RecallSource = { channel: null, recallReadyAtUnixMs: 0, lastChannelEnd: null };
const at = (serverNowMs: number, tick = TICK) => ({ serverNowMs, localNowMs: LOCAL_NOW, tick, tickHz: HZ });
const view = (s: Partial<RecallSource>) => recallViewOf({ ...idle, ...s }, at(SERVER_NOW));
const channel = (kind: ChannelKind) => create(ChannelStartedSchema, { kind, channelId: 1n, startedAtUnixMs: 998_000n, endsAtUnixMs: 1_008_000n });

describe("回城读条的 HUD 状态（P2-C10）", () => {
  it("没有读条、没有冷却：不显示", () => {
    expect(view({})).toBeNull();
    expect(view({ recallReadyAtUnixMs: 999_000 })).toBeNull();
  });

  it("回城与归营符读条：服务端时刻换成本地时刻", () => {
    expect(view({ channel: channel(ChannelKind.RECALL) })).toEqual({ state: "channeling", startedAtMs: 3_000, endsAtMs: 13_000 });
    expect(view({ channel: channel(ChannelKind.CAMP_TALISMAN) })).toEqual({ state: "channeling", startedAtMs: 3_000, endsAtMs: 13_000, via: "talisman" });
    const end = { outcome: "interrupted", kind: ChannelKind.CAMP_TALISMAN, reason: ChannelInterruptReason.CANCEL, cooldownReadyAtUnixMs: 0, tick: TICK } as const;
    expect(view({ lastChannelEnd: end })).toMatchObject({ state: "interrupted", reason: "cancel", via: "talisman" });
  });

  it("物品读条不占回城条", () => {
    expect(view({ channel: channel(ChannelKind.ITEM_USE) })).toBeNull();
  });

  it("被打断且冷却未到：显示原因与冷却；冷却到了就不再显示", () => {
    const end = { outcome: "interrupted", kind: ChannelKind.RECALL, reason: ChannelInterruptReason.DAMAGE, cooldownReadyAtUnixMs: 1_030_000, tick: 0 } as const;
    expect(view({ lastChannelEnd: end, recallReadyAtUnixMs: 1_030_000 })).toEqual({ state: "interrupted", reason: "damage", cooldownEndsAtMs: 35_000, resumed: false });
    expect(view({ lastChannelEnd: { ...end, reason: ChannelInterruptReason.CONTROL } })?.state).toBe("interrupted");
    expect(recallViewOf({ ...idle, lastChannelEnd: end, recallReadyAtUnixMs: 1_030_000 }, at(1_031_000))).toBeNull();
  });

  it("自己取消没有冷却（ISS-274②）：结束后按 HUD 配置的时长短暂显示，过了就不显示", () => {
    const end = { outcome: "interrupted", kind: ChannelKind.RECALL, reason: ChannelInterruptReason.MOVE, cooldownReadyAtUnixMs: 0, tick: TICK - 10 } as const;
    expect(view({ lastChannelEnd: end })).toEqual({ state: "interrupted", reason: "move", cooldownEndsAtMs: 0, resumed: false });
    // 2.5 秒 = 50 tick（20 Hz）：第 50 个 tick 起不再显示。
    expect(recallViewOf({ ...idle, lastChannelEnd: { ...end, tick: TICK - 49 } }, at(SERVER_NOW))?.state).toBe("interrupted");
    expect(recallViewOf({ ...idle, lastChannelEnd: { ...end, tick: TICK - 50 } }, at(SERVER_NOW))).toBeNull();
  });

  it("读条完成不留提示", () => {
    const end = { outcome: "completed", kind: ChannelKind.RECALL, reason: ChannelInterruptReason.UNSPECIFIED, cooldownReadyAtUnixMs: 0, tick: TICK } as const;
    expect(view({ lastChannelEnd: end })).toBeNull();
  });

  it("只有冷却（完成后、重连后）：显示冷却", () => {
    expect(view({ recallReadyAtUnixMs: 1_020_000 })).toEqual({ state: "cooldown", cooldownEndsAtMs: 25_000 });
  });

  it("本地时刻取整到配置的粒度：时钟估计的细小抖动不让 HUD 重绘", () => {
    const a = recallViewOf({ ...idle, recallReadyAtUnixMs: 1_020_000 }, at(SERVER_NOW + 3));
    expect(a).toEqual({ state: "cooldown", cooldownEndsAtMs: 25_000 });
  });

  it("不知道服务端时刻（0）：不显示", () => {
    expect(recallViewOf({ ...idle, channel: channel(ChannelKind.RECALL) }, at(0))).toBeNull();
  });
});
