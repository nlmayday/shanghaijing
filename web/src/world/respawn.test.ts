import { create } from "@bufbuild/protobuf";
import { describe, expect, it, vi } from "vitest";
import { EnvelopeSchema } from "../gen/shj/v1/common_pb";
import { ErrorCode, ErrorReplySchema } from "../gen/shj/v1/errors_pb";
import { RespawnChoice, RespawnResultSchema } from "../gen/shj/v1/world_pb";
import type { DownlinkMessage, IntentIssue } from "../net";
import type { KnownPayload } from "../net/codec";
import { createRespawnController, type RespawnNet } from "./respawn";

function fakeNet() {
  const downs = new Set<(m: DownlinkMessage) => void>();
  const issues = new Set<(i: IntentIssue) => void>();
  const sent: KnownPayload[] = [];
  let seq = 0;
  const net = {
    sendIntent: vi.fn((p: KnownPayload) => {
      sent.push(p);
      seq += 1;
      return `r${seq}`;
    }),
    subscribeDownlink: (l: (m: DownlinkMessage) => void) => {
      downs.add(l);
      return () => downs.delete(l);
    },
    subscribeIssues: (l: (i: IntentIssue) => void) => {
      issues.add(l);
      return () => issues.delete(l);
    },
    markQueried: vi.fn(() => true),
    retryIntent: vi.fn(() => true),
  } satisfies RespawnNet;
  const reply = (requestId: string, payload: KnownPayload): void =>
    downs.forEach((l) => l({ kind: "response", requestId, envelope: create(EnvelopeSchema, { payload }) as DownlinkMessage["envelope"] }));
  return {
    net,
    sent,
    result: (requestId: string) => reply(requestId, { case: "respawnResult", value: create(RespawnResultSchema) }),
    error: (requestId: string, code: ErrorCode) => reply(requestId, { case: "error", value: create(ErrorReplySchema, { code }) }),
    issue: (i: IntentIssue) => issues.forEach((l) => l(i)),
    listeners: () => downs.size + issues.size,
  };
}

const copyOf = (code: number): string => `copy:${code}`;

describe("复活控制器", () => {
  it("点复活发一次“就近复活点”意图，进入等待；等待中再点不重复发", () => {
    const f = fakeNet();
    const onChange = vi.fn();
    const c = createRespawnController(f.net, copyOf, onChange);
    expect(c.ui()).toEqual({ pending: false, failure: null });
    c.request();
    c.request();
    expect(f.sent).toHaveLength(1);
    const first = f.sent[0];
    expect(first?.case).toBe("respawnRequest");
    expect(first?.case === "respawnRequest" ? first.value.choice : null).toBe(RespawnChoice.NEAREST_POINT);
    expect(c.ui()).toEqual({ pending: true, failure: null });
    expect(onChange).toHaveBeenCalled();
  });

  it("收到复活结果：结束等待，没有失败", () => {
    const f = fakeNet();
    const c = createRespawnController(f.net, copyOf, vi.fn());
    c.request();
    f.result("r1");
    expect(c.ui()).toEqual({ pending: false, failure: null });
  });

  it("服务端拒绝（未到时刻）：结束等待并显示原因；再点会发新请求，失败原因清掉", () => {
    const f = fakeNet();
    const c = createRespawnController(f.net, copyOf, vi.fn());
    c.request();
    f.error("r1", ErrorCode.RESPAWN_NOT_READY);
    expect(c.ui()).toEqual({ pending: false, failure: `copy:${ErrorCode.RESPAWN_NOT_READY}` });
    c.request();
    expect(f.sent).toHaveLength(2);
    expect(c.ui()).toEqual({ pending: true, failure: null });
  });

  it("别的请求的回复不影响复活状态", () => {
    const f = fakeNet();
    const c = createRespawnController(f.net, copyOf, vi.fn());
    c.request();
    f.result("other");
    f.error("other", ErrorCode.INTERNAL);
    expect(c.ui().pending).toBe(true);
  });

  it("结果未知（超时或断线）：先标记已查询再沿用同一请求 ID 重试，不换新请求", () => {
    const f = fakeNet();
    const c = createRespawnController(f.net, copyOf, vi.fn());
    c.request();
    f.issue({ kind: "unknown", requestId: "r1" });
    expect(c.ui()).toEqual({ pending: false, failure: `copy:${ErrorCode.TIMEOUT}` });
    c.request();
    expect(f.net.markQueried).toHaveBeenCalledWith("r1");
    expect(f.net.retryIntent).toHaveBeenCalledWith("r1");
    expect(f.sent).toHaveLength(1);
    expect(c.ui().pending).toBe(true);
  });

  it("没有发出去（离线、超帧）：显示不可用原因，下次点发新请求", () => {
    const f = fakeNet();
    const c = createRespawnController(f.net, copyOf, vi.fn());
    c.request();
    f.issue({ kind: "offline", requestId: "r1" });
    expect(c.ui().failure).toBe(`copy:${ErrorCode.UNAVAILABLE}`);
    c.request();
    expect(f.sent).toHaveLength(2);
  });

  it("dispose 取消订阅，之后的回复不再通知", () => {
    const f = fakeNet();
    const onChange = vi.fn();
    const c = createRespawnController(f.net, copyOf, onChange);
    c.request();
    c.dispose();
    expect(f.listeners()).toBe(0);
    onChange.mockClear();
    f.result("r1");
    expect(onChange).not.toHaveBeenCalled();
  });
});
