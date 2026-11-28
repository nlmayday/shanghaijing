import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { ErrorReplySchema, HeartbeatSchema } from "../gen/shj/v1/common_pb";
import { createConnection, reconnectDelayMs, TRANSITIONS, type ConnectionStatus, type ReconnectPolicy } from "./connection";
import { createFakeClock } from "./testing/fake-clock";
import { createFakeServer } from "./testing/fake-server";
import { sequentialRequestIds } from "./request-id";

// 服务端握手下发的参数故意不用 05_technology/01 §4.1 的初始值，证明客户端没有写死。
const SERVER = { heartbeatIntervalMs: 1000, disconnectTimeoutMs: 3000, maxFrameBytes: 4096 };
const POLICY: ReconnectPolicy = { baseDelayMs: 500, maxDelayMs: 4000, maxAttempts: 3, jitterRatio: 0.5, handshakeTimeoutMs: 2000 };

const observed = new Set<string>();

function setup(random: () => number = () => 0.5) {
  const clock = createFakeClock(1_000_000);
  const server = createFakeServer(SERVER);
  const conn = createConnection({
    url: "ws://fake",
    socket: server,
    clock,
    random,
    policy: POLICY,
    requestIds: sequentialRequestIds("q"),
    clientBuild: "test",
  });
  const statuses: ConnectionStatus[] = [conn.getState().status];
  conn.subscribe((s) => {
    const prev = statuses[statuses.length - 1];
    if (prev !== s.status) observed.add(`${prev}->${s.status}`);
    statuses.push(s.status);
  });
  const step = (ms = 0): void => {
    server.flush();
    clock.advance(ms);
    server.flush();
  };
  return { clock, server, conn, statuses, step };
}

const heartbeat = () => ({ case: "heartbeat" as const, value: create(HeartbeatSchema, { clientTimeUnixMs: 1n }) });

describe("连接状态迁移", () => {
  it("未连接 → 连接中 → 握手 → 在线 → 断线重连 → 连接中 → 握手 → 在线", () => {
    const { conn, server, statuses, step } = setup();
    conn.connect();
    step();
    expect(conn.getState().status).toBe("online");
    server.drop();
    expect(conn.getState().status).toBe("reconnecting");
    step(POLICY.maxDelayMs);
    expect(statuses).toEqual(["idle", "connecting", "handshaking", "online", "reconnecting", "connecting", "handshaking", "online"]);
  });

  it("握手发送本客户端协议版本与构建号", () => {
    const { conn, server, step } = setup();
    conn.connect();
    step();
    const hs = server.received[0];
    expect(hs?.payload.case).toBe("handshakeRequest");
    expect(hs?.seq).toBe(1n);
  });

  it("连不上：逐次重试，超过上限进入已放弃并等待用户操作；用户重试后重新连接", () => {
    const { conn, server, step } = setup();
    server.nextConnect = "refuse";
    conn.connect();
    step();
    expect(conn.getState()).toMatchObject({ status: "reconnecting", attempt: 1 });
    for (let i = 0; i < POLICY.maxAttempts; i += 1) step(POLICY.maxDelayMs);
    expect(conn.getState().status).toBe("gave-up");
    step(60_000);
    expect(conn.getState().status).toBe("gave-up");
    server.nextConnect = "accept";
    conn.retry();
    step();
    expect(conn.getState()).toMatchObject({ status: "online", attempt: 0 });
  });

  it("握手失败或超时都转入重连；握手阶段重试耗尽进入已放弃", () => {
    const { conn, server, step } = setup();
    server.handshake = "error";
    conn.connect();
    step();
    expect(conn.getState()).toMatchObject({ status: "reconnecting", copyKey: "loc.err.internal" });
    server.handshake = "silent";
    step(POLICY.maxDelayMs);
    expect(conn.getState().status).toBe("handshaking");
    step(POLICY.handshakeTimeoutMs);
    expect(conn.getState().status).toBe("reconnecting");
    step(POLICY.maxDelayMs);
    step(POLICY.handshakeTimeoutMs);
    step(POLICY.maxDelayMs);
    step(POLICY.handshakeTimeoutMs);
    expect(conn.getState().status).toBe("gave-up");
  });

  it("版本不兼容：进入需要升级，不再自动重连", () => {
    const { conn, server, step } = setup();
    server.handshake = "incompatible";
    conn.connect();
    step(60_000);
    expect(conn.getState()).toMatchObject({ status: "upgrade-required", copyKey: "loc.err.version_incompatible" });
    expect(server.connections).toBe(1);
  });

  it("用户主动断开后不自动重连；之后可以重新连接", () => {
    const { conn, server, step } = setup();
    conn.connect();
    step();
    conn.disconnect();
    expect(conn.getState().status).toBe("closed");
    step(60_000);
    expect(conn.getState().status).toBe("closed");
    expect(server.connections).toBe(1);
    conn.connect();
    step();
    expect(conn.getState().status).toBe("online");
  });

  it("任何阶段都可以主动断开", () => {
    for (const reach of ["connecting", "handshaking", "reconnecting", "gave-up"] as const) {
      const { conn, server, step } = setup();
      if (reach === "handshaking") server.handshake = "silent";
      if (reach === "reconnecting" || reach === "gave-up") server.nextConnect = "refuse";
      conn.connect();
      if (reach !== "connecting") step();
      if (reach === "gave-up") for (let i = 0; i < POLICY.maxAttempts; i += 1) step(POLICY.maxDelayMs);
      expect(conn.getState().status).toBe(reach);
      conn.disconnect();
      expect(conn.getState().status).toBe("closed");
    }
  });
});

describe("心跳与断线判定", () => {
  it("心跳间隔取握手下发值", () => {
    const { conn, server, step } = setup();
    conn.connect();
    step();
    const count = () => server.received.filter((e) => e.payload.case === "heartbeat").length;
    step(SERVER.heartbeatIntervalMs - 1);
    expect(count()).toBe(0);
    step(1);
    expect(count()).toBe(1);
    step(SERVER.heartbeatIntervalMs * 3);
    expect(count()).toBe(4);
  });

  it("超过判定时长没有任何下行即视为断线；期间有下行则不断", () => {
    const { conn, server, step } = setup();
    server.ackHeartbeats = false;
    conn.connect();
    step();
    step(SERVER.disconnectTimeoutMs - 500);
    server.push(heartbeat());
    step(SERVER.disconnectTimeoutMs - 1);
    expect(conn.getState().status).toBe("online");
    step(1);
    expect(conn.getState().status).toBe("reconnecting");
    expect(server.isOpen()).toBe(false);
  });
});

describe("重连间隔", () => {
  it("逐次加长、带抖动、有上限", () => {
    const delays = (r: number) => [1, 2, 3, 4, 5, 6].map((n) => reconnectDelayMs(POLICY, n, () => r));
    expect(delays(0)).toEqual([250, 500, 1000, 2000, 2000, 2000]);
    expect(delays(1)).toEqual([500, 1000, 2000, 4000, 4000, 4000]);
    for (const r of [0, 0.3, 0.7, 1]) {
      const d = delays(r);
      d.forEach((v) => expect(v).toBeLessThanOrEqual(POLICY.maxDelayMs));
    }
    // 抖动下仍不倒退：第 n+1 次的最小值不小于第 n 次的最大值
    expect(reconnectDelayMs(POLICY, 3, () => 0)).toBeGreaterThanOrEqual(reconnectDelayMs(POLICY, 2, () => 1));
  });
});

describe("未确认请求", () => {
  it("断线时未收到响应的请求，重连后用同一个请求 ID 重发一次；重复响应只处理一次", () => {
    const { conn, server, step } = setup();
    const responses: string[] = [];
    conn.onResponse((id) => responses.push(id));
    conn.connect();
    step();
    const id = conn.request({ case: "error", value: create(ErrorReplySchema, {}) });
    expect(id).toBe("q-1");
    server.drop();
    step(POLICY.maxDelayMs);
    expect(conn.getState().status).toBe("online");
    const sends = server.received.filter((e) => e.requestId === "q-1");
    expect(sends).toHaveLength(2);
    expect(sends[1]?.seq).toBeGreaterThan(0n);
    step(POLICY.maxDelayMs); // 再过一段时间也不会多发
    expect(server.received.filter((e) => e.requestId === "q-1")).toHaveLength(2);
    server.push(heartbeat(), "q-1");
    server.push(heartbeat(), "q-1");
    expect(responses).toEqual(["q-1"]);
  });

  it("已确认的请求重连后不再重发", () => {
    const { conn, server, step } = setup();
    conn.connect();
    step();
    const id = conn.request(heartbeat());
    server.push(heartbeat(), id);
    server.drop();
    step(POLICY.maxDelayMs);
    expect(server.received.filter((e) => e.requestId === id)).toHaveLength(1);
  });

  it("每个连接的序号从 1 开始，确认号回报已收到的最大下行序号", () => {
    const { conn, server, step } = setup();
    conn.connect();
    step();
    server.push(heartbeat());
    server.push(heartbeat());
    conn.request(heartbeat());
    const last = server.received[server.received.length - 1];
    expect(last?.seq).toBe(2n);
    expect(last?.ack).toBe(3n); // 握手响应 + 两次推送
  });

  it("离线时发起的请求排队，上线后发出", () => {
    const { conn, server, step } = setup();
    const id = conn.request(heartbeat());
    conn.connect();
    step();
    expect(server.received.filter((e) => e.requestId === id)).toHaveLength(1);
  });
});

describe("状态事件", () => {
  it("状态变化对外发出事件，可以退订", () => {
    const { conn, step } = setup();
    const seen: ConnectionStatus[] = [];
    const off = conn.subscribe((s) => seen.push(s.status));
    conn.connect();
    step();
    off();
    conn.disconnect();
    expect(seen).toEqual(["connecting", "handshaking", "online"]);
  });

  it("状态机的每条迁移边都有测试走到", () => {
    const declared = TRANSITIONS.map(([from, to]) => `${from}->${to}`).sort();
    expect([...observed].sort()).toEqual(declared);
  });
});
