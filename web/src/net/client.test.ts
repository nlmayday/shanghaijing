import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { ErrorCode, ErrorReplySchema } from "../gen/shj/v1/errors_pb";
import { MoveIntentSchema, RespawnRequestSchema } from "../gen/shj/v1/world_pb";
import { createNetClient } from "./client";
import { sequentialRequestIds } from "./request-id";
import { createFakeClock } from "./testing/fake-clock";
import { createFakeServer } from "./testing/fake-server";

const SERVER = { heartbeatIntervalMs: 1000, disconnectTimeoutMs: 3000, maxFrameBytes: 4096, requestTimeoutMs: 2500, correctionThresholdMm: 1000 };
const TICKET = "ticket-fixture";

async function settle(): Promise<void> {
  for (let i = 0; i < 6; i += 1) await Promise.resolve();
}

function setup() {
  const clock = createFakeClock(0);
  const server = createFakeServer(SERVER);
  const client = createNetClient({
    url: "ws://fake",
    socket: server,
    clock,
    random: () => 0.5,
    policy: { baseDelayMs: 500, maxDelayMs: 4000, maxAttempts: 3, jitterRatio: 0.5, handshakeTimeoutMs: 2000 },
    requestIds: sequentialRequestIds("c"),
    clientBuild: "test",
    acquireTicket: async () => TICKET,
  });
  const step = async (ms = 0): Promise<void> => {
    await settle();
    server.flush();
    clock.advance(ms);
    await settle();
    server.flush();
  };
  return { client, server, step };
}

const respawn = () => ({ case: "respawnRequest" as const, value: create(RespawnRequestSchema, {}) });
const errorReply = (code: ErrorCode) => ({ case: "error" as const, value: create(ErrorReplySchema, { code }) });

describe("网络层对上层的三个接口", () => {
  it("发送意图：返回请求 ID；移动意图没有请求 ID", async () => {
    const { client, server, step } = setup();
    client.connect();
    await step();
    expect(client.sendIntent(respawn())).toBe("c-1");
    expect(client.sendIntent({ case: "moveIntent", value: create(MoveIntentSchema, {}) })).toBe("");
    expect(server.received.map((e) => e.payload.case).filter((c) => c !== "heartbeat")).toEqual(["handshakeRequest", "respawnRequest", "moveIntent"]);
  });

  it("订阅下行：推送与按请求 ID 配对的响应都从这里来，可以退订", async () => {
    const { client, server, step } = setup();
    const seen: { kind: string; requestId: string; payload: string }[] = [];
    const off = client.subscribeDownlink((m) => seen.push({ kind: m.kind, requestId: m.requestId, payload: m.envelope.payload.case }));
    client.connect();
    await step();
    const id = client.sendIntent(respawn());
    server.push(errorReply(ErrorCode.RESPAWN_NOT_READY), id);
    server.push(errorReply(ErrorCode.WORLD_BUSY));
    off();
    server.push(errorReply(ErrorCode.WORLD_BUSY));
    expect(seen).toEqual([
      { kind: "response", requestId: id, payload: "error" },
      { kind: "push", requestId: "", payload: "error" },
    ]);
  });

  it("连接状态：订阅得到后续状态；意图的未知结果从问题通道通知", async () => {
    const { client, step } = setup();
    const states: string[] = [];
    const issues: string[] = [];
    client.subscribeState((s) => states.push(s.status));
    client.subscribeIssues((i) => issues.push(`${i.kind}:${i.requestId}`));
    expect(client.getState().status).toBe("idle");
    client.connect();
    await step();
    expect(states).toEqual(["connecting", "handshaking", "online"]);
    const id = client.sendIntent(respawn()); // 未知判定取握手下发的请求超时（DEC-2026-116）
    await step(SERVER.requestTimeoutMs - 1);
    expect(issues).toEqual([]);
    await step(1);
    expect(issues).toEqual([`unknown:${id}`]);
    expect(client.intentStatus(id)).toBe("unknown");
    expect(client.markQueried(id)).toBe(true);
    expect(client.retryIntent(id)).toBe(true);
  });
  it("发送意图可以指定请求 ID（资产命令体里的 request_id 须与信封一致）；同一 ID 重发后的回复照常交给上层", async () => {
    const { client, server, step } = setup();
    const seen: string[] = [];
    client.subscribeDownlink((m) => seen.push(`${m.kind}:${m.requestId}`));
    client.connect();
    await step();
    expect(client.sendIntent(respawn(), "fixed-1")).toBe("fixed-1");
    expect(server.received.at(-1)?.requestId).toBe("fixed-1");
    server.push(errorReply(ErrorCode.WORLD_BUSY), "fixed-1");
    expect(client.sendIntent(respawn(), "fixed-1")).toBe("fixed-1");
    server.push(errorReply(ErrorCode.WORLD_BUSY), "fixed-1");
    expect(seen).toEqual(["response:fixed-1", "response:fixed-1"]);
    expect(client.sendIntent(respawn())).toBe("c-1");
  });
});
