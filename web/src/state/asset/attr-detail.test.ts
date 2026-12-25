import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { AttributeDetailViewSchema } from "../../gen/shj/v1/world_combat_pb";
import { ErrorCode, ErrorReplySchema } from "../../gen/shj/v1/errors_pb";
import { createAttrDetailStore } from "./attr-detail";
import { createFakeAssetNet } from "./testing/fake-net";

const view = (panelVersion: bigint, statId = "HP_MAX") => create(AttributeDetailViewSchema, { panelVersion, attributes: [{ statId, value: 100n }] });

describe("属性明细（UI-CHAR-002，AttributeDetailRequest 订阅）：只存服务端的完整视图", () => {
  it("打开发 subscribe=true；回复按请求 ID 对上后保存", () => {
    const net = createFakeAssetNet();
    const store = createAttrDetailStore(net);
    store.open();
    const sent = net.sentOf("attributeDetailRequest");
    expect(sent[0]?.payload.value).toMatchObject({ subscribe: true });
    net.deliver({ case: "attributeDetailView", value: view(3n) }, sent[0]?.requestId);
    expect(store.get().view?.panelVersion).toBe(3n);
  });
  it("订阅期间的推送（请求 ID 为空）整体替换；比已有版本旧的丢弃", () => {
    const net = createFakeAssetNet();
    const store = createAttrDetailStore(net);
    store.open();
    net.deliver({ case: "attributeDetailView", value: view(3n) }, net.sentOf("attributeDetailRequest")[0]?.requestId);
    net.deliver({ case: "attributeDetailView", value: view(5n, "DEF") }, "");
    expect(store.get().view?.attributes[0]?.statId).toBe("DEF");
    net.deliver({ case: "attributeDetailView", value: view(4n) }, "");
    expect(store.get().view?.panelVersion).toBe(5n);
  });
  it("关闭发 subscribe=false", () => {
    const net = createFakeAssetNet();
    const store = createAttrDetailStore(net);
    store.open();
    store.close();
    expect(net.sentOf("attributeDetailRequest")[1]?.payload.value).toMatchObject({ subscribe: false });
  });
  it("请求失败（ErrorReply）：标为失败，旧视图保留；再打开清掉失败", () => {
    const net = createFakeAssetNet();
    const store = createAttrDetailStore(net);
    store.open();
    const id = net.sentOf("attributeDetailRequest")[0]?.requestId ?? "";
    net.deliver({ case: "attributeDetailView", value: view(3n) }, id);
    store.open();
    net.deliver({ case: "error", value: create(ErrorReplySchema, { code: ErrorCode.UNAVAILABLE }) }, net.sentOf("attributeDetailRequest")[1]?.requestId);
    expect(store.get()).toMatchObject({ failed: true });
    expect(store.get().view?.panelVersion).toBe(3n);
    store.open();
    expect(store.get().failed).toBe(false);
  });
});

describe("断线重连后补订阅（后端 2026-12-25：断线即清订阅，重连后客户端重发）", () => {
  it("窗口开着时重连上线：再发一次 subscribe=true；窗口已关不发", () => {
    const net = createFakeAssetNet();
    const store = createAttrDetailStore(net);
    store.open();
    net.setStatus("reconnecting");
    net.setStatus("online");
    expect(net.sentOf("attributeDetailRequest").map((s) => (s.payload.value as { subscribe: boolean }).subscribe)).toEqual([true, true]);
    store.close();
    net.setStatus("reconnecting");
    net.setStatus("online");
    expect(net.sentOf("attributeDetailRequest")).toHaveLength(3);
  });
});
