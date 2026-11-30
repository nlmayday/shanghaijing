import { create } from "@bufbuild/protobuf";
import { describe, expect, it, vi } from "vitest";
import { EnvelopeSchema } from "../gen/shj/v1/common_pb";
import { ErrorCode, ErrorReplySchema } from "../gen/shj/v1/errors_pb";
import type { ConnectionState, DownlinkMessage } from "../net";
import type { KnownPayload } from "../net/codec";
import { watchReenter } from "./reenter";

function fakeNet(initial: ConnectionState["status"]) {
  let state: ConnectionState = { status: initial, attempt: 0 };
  const states = new Set<(s: ConnectionState) => void>();
  const downs = new Set<(m: DownlinkMessage) => void>();
  const sent: KnownPayload[] = [];
  const net = {
    sendIntent: vi.fn((p: KnownPayload) => {
      sent.push(p);
      return `r${sent.length}`;
    }),
    subscribeState: (l: (s: ConnectionState) => void) => {
      states.add(l);
      return () => states.delete(l);
    },
    subscribeDownlink: (l: (m: DownlinkMessage) => void) => {
      downs.add(l);
      return () => downs.delete(l);
    },
    getState: () => state,
  };
  return {
    net,
    sent,
    go(status: ConnectionState["status"]) {
      state = { status, attempt: 0 };
      states.forEach((l) => l(state));
    },
    error(requestId: string, code: ErrorCode) {
      const payload: KnownPayload = { case: "error", value: create(ErrorReplySchema, { code }) };
      downs.forEach((l) => l({ kind: "response", requestId, envelope: create(EnvelopeSchema, { payload }) as DownlinkMessage["envelope"] }));
    },
    listeners: () => states.size + downs.size,
  };
}

const hashes = (sent: readonly KnownPayload[]): string[] => sent.flatMap((p) => (p.case === "enterWorldRequest" ? [p.value.mapContentHash] : []));

describe("断线重连后重发 EnterWorldRequest", () => {
  it("掉线后重新上线：发一次，带当前地图内容哈希", () => {
    const f = fakeNet("online");
    watchReenter({ net: f.net, mapContentHash: () => "hash-9", onRejected: vi.fn() });
    f.go("reconnecting");
    f.go("connecting");
    f.go("handshaking");
    expect(f.sent).toHaveLength(0);
    f.go("online");
    expect(hashes(f.sent)).toEqual(["hash-9"]);
  });

  it("一直在线时不发；同一次上线不重复发", () => {
    const f = fakeNet("online");
    watchReenter({ net: f.net, mapContentHash: () => "h", onRejected: vi.fn() });
    f.go("online");
    f.go("online");
    expect(f.sent).toHaveLength(0);
    f.go("reconnecting");
    f.go("online");
    f.go("online");
    expect(f.sent).toHaveLength(1);
  });

  it("每次重连都发一次；每次取当时的哈希", () => {
    const f = fakeNet("online");
    let hash = "a";
    watchReenter({ net: f.net, mapContentHash: () => hash, onRejected: vi.fn() });
    f.go("reconnecting");
    f.go("online");
    hash = "b";
    f.go("reconnecting");
    f.go("online");
    expect(hashes(f.sent)).toEqual(["a", "b"]);
  });

  it("手动重试（已放弃后重新连上）同样重发", () => {
    const f = fakeNet("online");
    watchReenter({ net: f.net, mapContentHash: () => "h", onRejected: vi.fn() });
    f.go("reconnecting");
    f.go("gave-up");
    f.go("connecting");
    f.go("online");
    expect(f.sent).toHaveLength(1);
  });

  it("监听时已经掉线：重新上线也发", () => {
    const f = fakeNet("reconnecting");
    watchReenter({ net: f.net, mapContentHash: () => "h", onRejected: vi.fn() });
    f.go("online");
    expect(f.sent).toHaveLength(1);
  });

  it("会话失效、需要更新：不发（也不会再上线）", () => {
    const f = fakeNet("online");
    watchReenter({ net: f.net, mapContentHash: () => "h", onRejected: vi.fn() });
    f.go("session-lost");
    f.go("upgrade-required");
    expect(f.sent).toHaveLength(0);
  });

  it("服务端拒绝重新进入：通知上层并带错误码；别的请求的错误不算", () => {
    const f = fakeNet("online");
    const onRejected = vi.fn();
    watchReenter({ net: f.net, mapContentHash: () => "h", onRejected });
    f.go("reconnecting");
    f.go("online");
    f.error("other", ErrorCode.INTERNAL);
    expect(onRejected).not.toHaveBeenCalled();
    f.error("r1", ErrorCode.WORLD_MAP_UNAVAILABLE);
    expect(onRejected).toHaveBeenCalledWith(ErrorCode.WORLD_MAP_UNAVAILABLE);
  });

  it("停止监听后不再发", () => {
    const f = fakeNet("online");
    const stop = watchReenter({ net: f.net, mapContentHash: () => "h", onRejected: vi.fn() });
    stop();
    expect(f.listeners()).toBe(0);
    f.go("reconnecting");
    f.go("online");
    expect(f.sent).toHaveLength(0);
  });
});
