import { describe, expect, it } from "vitest";
import type { NetClient } from "../net";
import { createNetFeed } from "./feed";
import { resolveFeedSource } from "./feed-source";

const handoff = () => {
  const net = { subscribeDownlink: () => () => undefined, sendIntent: () => "" } as unknown as NetClient;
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
