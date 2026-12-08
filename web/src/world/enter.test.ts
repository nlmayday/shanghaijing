import { create } from "@bufbuild/protobuf";
import { beforeEach, describe, expect, it } from "vitest";
import { ErrorCode, ErrorReplySchema } from "../gen/shj/v1/errors_pb";
import { createNetClient } from "../net/client";
import { createFakeClock } from "../net/testing/fake-clock";
import { createFakeServer } from "../net/testing/fake-server";
import { sequentialRequestIds } from "../net/request-id";
import { appearance, snapshotEnvelope } from "../state/world/testing/fixtures";
import { enterWorld, type EnterWorldResult } from "./enter";
import { createNetFeed } from "./feed";
import { hasHandoff, takeHandoff } from "./handoff";

const SERVER = { heartbeatIntervalMs: 1000, disconnectTimeoutMs: 3000, maxFrameBytes: 4096, requestTimeoutMs: 2500, correctionThresholdMm: 1000 };
const POLICY = { baseDelayMs: 500, maxDelayMs: 4000, maxAttempts: 3, jitterRatio: 0, handshakeTimeoutMs: 2000 };
const TIMEOUT_MS = 8000;

async function settle(): Promise<void> {
  for (let i = 0; i < 8; i += 1) await Promise.resolve();
}

function setup() {
  const clock = createFakeClock(1_000_000);
  const server = createFakeServer(SERVER);
  const net = createNetClient({
    url: "ws://fake",
    socket: server,
    clock,
    random: () => 0.5,
    policy: POLICY,
    requestIds: sequentialRequestIds("q"),
    clientBuild: "test",
    acquireTicket: () => Promise.resolve("t-1"),
  });
  let result: EnterWorldResult | null = null;
  const run = (): void => {
    void enterWorld({
      net,
      characterId: "c-1",
      createFeed: createNetFeed,
      clock,
      timeoutMs: TIMEOUT_MS,
      mapContentHash: "cached-hash",
    }).then((r) => {
      result = r;
    });
  };
  const step = async (ms = 0): Promise<void> => {
    await settle();
    server.flush();
    clock.advance(ms);
    await settle();
    server.flush();
    await settle();
  };
  const cases = (): string[] => server.received.map((e) => e.payload.case ?? "");
  const enterRequestId = (): string => server.received.find((e) => e.payload.case === "enterWorldRequest")?.requestId ?? "";
  const snapshot = () => {
    const payload = snapshotEnvelope(10, [appearance(7n)]).payload;
    if (payload.case !== "worldSnapshot") throw new Error("fixture");
    return payload;
  };
  return { clock, server, net, run, step, cases, enterRequestId, snapshot, result: () => result };
}

beforeEach(() => {
  takeHandoff();
});

describe("进入世界", () => {
  it("先握手，再发 EnterWorldRequest（带缓存的地图哈希）；收到首个快照之前不算完成", async () => {
    const s = setup();
    s.run();
    await s.step();
    expect(s.cases().filter((c) => c !== "heartbeat")).toEqual(["handshakeRequest", "enterWorldRequest"]);
    const req = s.server.received.find((e) => e.payload.case === "enterWorldRequest");
    expect(req?.payload.case === "enterWorldRequest" && req.payload.value.mapContentHash).toBe("cached-hash");
    expect(s.result()).toBeNull();
    expect(hasHandoff()).toBe(false);
  });

  it("收到快照后成功：交接的是同一个 NetClient，数据源已有快照，并回了 ResumeAck", async () => {
    const s = setup();
    s.run();
    await s.step();
    s.server.push(s.snapshot(), s.enterRequestId());
    await s.step();
    expect(s.result()).toEqual({ ok: true });
    const handoff = takeHandoff();
    expect(handoff?.net).toBe(s.net);
    expect(handoff?.characterId).toBe("c-1");
    expect(handoff?.feed.simulated).toBe(false);
    expect(handoff?.feed.store.get().phase).toBe("ready");
    expect(handoff?.feed.store.get().entities.size).toBe(1);
    expect(s.cases()).toContain("resumeAck");
    expect(s.net.getState().status).toBe("online");
  });

  it("握手被拒（会话失效）：失败，不发 EnterWorldRequest，没有交接，连接已关闭", async () => {
    const s = setup();
    s.server.handshake = "error";
    s.server.handshakeErrorCode = ErrorCode.AUTH_SESSION_INVALID;
    s.run();
    await s.step();
    expect(s.result()).toMatchObject({ ok: false, code: ErrorCode.AUTH_SESSION_INVALID, copyKey: "loc.err.auth_session_invalid" });
    expect(s.cases()).not.toContain("enterWorldRequest");
    expect(hasHandoff()).toBe(false);
    expect(s.net.getState().status).toBe("closed");
  });

  it("版本不兼容：失败并带版本错误码", async () => {
    const s = setup();
    s.server.handshake = "incompatible";
    s.run();
    await s.step();
    expect(s.result()).toMatchObject({ ok: false, code: ErrorCode.VERSION_INCOMPATIBLE, copyKey: "loc.err.version_incompatible" });
    expect(s.net.getState().status).toBe("upgrade-required"); // 已停止，不再重连
    expect(hasHandoff()).toBe(false);
  });

  it("连不上：第一次失败就回选角页，不进入后台重连", async () => {
    const s = setup();
    s.server.nextConnect = "refuse";
    s.run();
    await s.step();
    expect(s.result()).toMatchObject({ ok: false });
    expect(s.net.getState().status).toBe("closed");
    await s.step(POLICY.maxDelayMs * 2);
    expect(s.server.connections).toBe(0);
  });

  it("世界进入被服务端拒绝（ErrorReply 带原请求 ID）：按错误码提示，没有交接", async () => {
    const s = setup();
    s.run();
    await s.step();
    s.server.push({ case: "error", value: create(ErrorReplySchema, { code: ErrorCode.WORLD_MAP_UNAVAILABLE }) }, s.enterRequestId());
    await s.step();
    expect(s.result()).toEqual({ ok: false, code: ErrorCode.WORLD_MAP_UNAVAILABLE, copyKey: "loc.err.world_map_unavailable" });
    expect(hasHandoff()).toBe(false);
    expect(s.net.getState().status).toBe("closed");
  });

  it.each([ErrorCode.WORLD_MAP_UNAVAILABLE, ErrorCode.CHARACTER_LEASE_HELD, ErrorCode.UNAVAILABLE])(
    "进入失败（%i）后服务端按 B09 保持连接，由客户端主动关闭：套接字关闭、不重连、数据源释放",
    async (code) => {
      const s = setup();
      s.run();
      await s.step();
      s.server.push({ case: "error", value: create(ErrorReplySchema, { code }) }, s.enterRequestId());
      await s.step();
      expect(s.result()).toMatchObject({ ok: false, code });
      expect(s.server.isOpen()).toBe(false);
      await s.step(POLICY.maxDelayMs * 2);
      expect(s.server.connections).toBe(1);
      expect(hasHandoff()).toBe(false);
    },
  );

  it("超时没有快照：失败并关闭连接；迟到的快照不再产生交接", async () => {
    const s = setup();
    s.run();
    await s.step();
    await s.step(TIMEOUT_MS);
    expect(s.result()).toMatchObject({ ok: false, code: ErrorCode.TIMEOUT, copyKey: "loc.err.timeout" });
    expect(s.net.getState().status).toBe("closed");
    s.server.push(s.snapshot(), s.enterRequestId());
    await s.step();
    expect(hasHandoff()).toBe(false);
  });
});
