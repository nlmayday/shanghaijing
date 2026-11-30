import { describe, expect, it } from "vitest";
import type { ConnectionState, NetClient } from "../net";
import { createNetFeed } from "./feed";
import { resolveFeedSource } from "./feed-source";

const handoff = () => {
  const net = { subscribeDownlink: () => () => undefined, sendIntent: () => "", getState: () => ({ status: "idle" }) } as unknown as NetClient;
  return { net, feed: createNetFeed(net), characterId: "c-1" };
};

describe("世界页的数据源选择", () => {
  it("有选角交接：用交接里的真实数据源，即使开着开发开关也不用模拟源", () => {
    const h = handoff();
    expect(resolveFeedSource(h, true)).toEqual({ kind: "net", handoff: h });
    expect(resolveFeedSource(h, false)).toEqual({ kind: "net", handoff: h });
  });

  it("没有交接且开发开关打开：用模拟源", () => {
    expect(resolveFeedSource(null, true)).toEqual({ kind: "mock" });
  });

  it("没有交接且是正式构建：没有可用数据源，回选角", () => {
    expect(resolveFeedSource(null, false)).toEqual({ kind: "none" });
  });
});

describe("真实数据源的纠偏阈值（DEC-2026-120②）", () => {
  const netWith = (state: ConnectionState): NetClient =>
    ({ subscribeDownlink: () => () => undefined, sendIntent: () => "", getState: () => state }) as unknown as NetClient;

  it("取当前连接握手下发的值", () => {
    const params = { heartbeatIntervalMs: 1000, disconnectTimeoutMs: 3000, maxFrameBytes: 4096, requestTimeoutMs: 2500, correctionThresholdMm: 750, pathMaxPoints: 0 };
    const feed = createNetFeed(netWith({ status: "online", attempt: 0, params }));
    expect(feed.correctionThresholdMm()).toBe(750);
    feed.dispose();
  });

  it("折线路点上限取握手下发值，没握手为 0（不限）", () => {
    const params = { heartbeatIntervalMs: 1000, disconnectTimeoutMs: 3000, maxFrameBytes: 4096, requestTimeoutMs: 2500, correctionThresholdMm: 750, pathMaxPoints: 12 };
    const online = createNetFeed(netWith({ status: "online", attempt: 0, params }));
    expect(online.pathMaxPoints()).toBe(12);
    online.dispose();
    const connecting = createNetFeed(netWith({ status: "connecting", attempt: 0 }));
    expect(connecting.pathMaxPoints()).toBe(0);
    connecting.dispose();
  });

  it("还没握手时没有值", () => {
    const feed = createNetFeed(netWith({ status: "connecting", attempt: 0 }));
    expect(feed.correctionThresholdMm()).toBeNull();
    feed.dispose();
  });
});
