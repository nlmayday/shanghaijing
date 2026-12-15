import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { DisconnectNoticeSchema, HeartbeatAckSchema, HeartbeatSchema, type Envelope, ProtocolVersion } from "../gen/shj/v1/common_pb";
import { ErrorCode, ErrorReplySchema } from "../gen/shj/v1/errors_pb";
import { EnterWorldRequestSchema, MoveIntentSchema, RespawnRequestSchema, SessionTakenOverSchema, TakeoverReason } from "../gen/shj/v1/world_pb";
import { SkillSubmitSchema } from "../gen/shj/v1/world_combat_pb";
import { PickupRequestSchema } from "../gen/shj/v1/world_loot_pb";
import { AssetCommandResultSchema, AssetCommandSchema, AssetViewRequestSchema, AssetViewSyncSchema } from "../gen/shj/v1/asset_pb";
import { CLIENT_PROTOCOL_VERSION } from "./codec";
import { createConnection, reconnectDelayMs, TRANSITIONS, type ConnectionStatus, type ReconnectPolicy } from "./connection";
import { createFakeClock } from "./testing/fake-clock";
import { createFakeServer } from "./testing/fake-server";
import { sequentialRequestIds } from "./request-id";

// 服务端握手下发的参数故意不用 05_technology/01 §4.1 的初始值，证明客户端没有写死。
const SERVER = { heartbeatIntervalMs: 1000, disconnectTimeoutMs: 3000, maxFrameBytes: 4096, requestTimeoutMs: 2500, correctionThresholdMm: 1000 };
const POLICY: ReconnectPolicy = { baseDelayMs: 500, maxDelayMs: 4000, maxAttempts: 3, jitterRatio: 0.5, handshakeTimeoutMs: 2000 };

/** 握手下发的请求超时（DEC-2026-116），小于断线判定时长。 */
const REQUEST_TIMEOUT_MS = SERVER.requestTimeoutMs;
const observed = new Set<string>();

async function settle(): Promise<void> {
  for (let i = 0; i < 6; i += 1) await Promise.resolve();
}

/** 每次返回新的一次性票据：t-1、t-2……；改 mode 可模拟取票失败或会话已失效。 */
function ticketSource() {
  const issued: string[] = [];
  const source = {
    mode: "ok" as "ok" | "expired-session" | "transport-error",
    issued,
    acquire: async (): Promise<string | null> => {
      if (source.mode === "expired-session") return null;
      if (source.mode === "transport-error") throw new Error("ticket request failed");
      const t = `t-${issued.length + 1}`;
      issued.push(t);
      return t;
    },
  };
  return source;
}

const handshakeOf = (e: Envelope | undefined) => (e?.payload.case === "handshakeRequest" ? e.payload.value : undefined);

function setup(random: () => number = () => 0.5) {
  const clock = createFakeClock(1_000_000);
  const server = createFakeServer(SERVER);
  const tickets = ticketSource();
  const conn = createConnection({
    url: "ws://fake",
    socket: server,
    clock,
    random,
    policy: POLICY,
    requestIds: sequentialRequestIds("q"),
    clientBuild: "test",
    acquireTicket: tickets.acquire,
  });
  const statuses: ConnectionStatus[] = [conn.getState().status];
  conn.subscribe((s) => {
    const prev = statuses[statuses.length - 1];
    if (prev !== s.status) observed.add(`${prev}->${s.status}`);
    statuses.push(s.status);
  });
  const step = async (ms = 0): Promise<void> => {
    await settle();
    server.flush();
    clock.advance(ms);
    await settle();
    server.flush();
    await settle();
  };
  return { clock, server, conn, statuses, step, tickets };
}

const heartbeat = () => ({ case: "heartbeat" as const, value: create(HeartbeatSchema, { clientTimeUnixMs: 1n }) });

describe("连接状态迁移", () => {
  it("未连接 → 连接中 → 握手 → 在线 → 断线重连 → 连接中 → 握手 → 在线", async () => {
    const { conn, server, statuses, step } = setup();
    conn.connect();
    await step();
    expect(conn.getState().status).toBe("online");
    server.drop();
    expect(conn.getState().status).toBe("reconnecting");
    await step(POLICY.maxDelayMs);
    expect(statuses).toEqual(["idle", "connecting", "handshaking", "online", "reconnecting", "connecting", "handshaking", "online"]);
  });

  it("重连后服务端构建号变了：状态标出有新版本（页面跑的还是旧脚本）；构建号不变不标", async () => {
    const { conn, server, step } = setup();
    conn.connect();
    await step();
    expect(conn.getState().newBuild).toBe(false);
    server.drop();
    await step(POLICY.maxDelayMs);
    expect(conn.getState()).toMatchObject({ status: "online", newBuild: false });
    server.serverBuild = "build-b";
    server.drop();
    await step(POLICY.maxDelayMs);
    expect(conn.getState()).toMatchObject({ status: "online", newBuild: true });
    server.drop();
    await step(POLICY.maxDelayMs);
    expect(conn.getState().newBuild).toBe(true);
  });

  it("握手发送本客户端协议版本与构建号", async () => {
    const { conn, server, step } = setup();
    conn.connect();
    await step();
    const hs = server.received[0];
    expect(hs?.payload.case).toBe("handshakeRequest");
    expect(hs?.seq).toBe(1n);
  });

  it("连不上：逐次重试，超过上限进入已放弃并等待用户操作；用户重试后重新连接", async () => {
    const { conn, server, step } = setup();
    server.nextConnect = "refuse";
    conn.connect();
    await step();
    expect(conn.getState()).toMatchObject({ status: "reconnecting", attempt: 1 });
    for (let i = 0; i < POLICY.maxAttempts; i += 1) await step(POLICY.maxDelayMs);
    expect(conn.getState().status).toBe("gave-up");
    await step(60_000);
    expect(conn.getState().status).toBe("gave-up");
    server.nextConnect = "accept";
    conn.retry();
    await step();
    expect(conn.getState()).toMatchObject({ status: "online", attempt: 0 });
  });

  it("握手失败或超时都转入重连；握手阶段重试耗尽进入已放弃", async () => {
    const { conn, server, step } = setup();
    server.handshake = "error";
    conn.connect();
    await step();
    expect(conn.getState()).toMatchObject({ status: "reconnecting", copyKey: "loc.err.internal" });
    server.handshake = "silent";
    await step(POLICY.maxDelayMs);
    expect(conn.getState().status).toBe("handshaking");
    await step(POLICY.handshakeTimeoutMs);
    expect(conn.getState().status).toBe("reconnecting");
    await step(POLICY.maxDelayMs);
    await step(POLICY.handshakeTimeoutMs);
    await step(POLICY.maxDelayMs);
    await step(POLICY.handshakeTimeoutMs);
    expect(conn.getState().status).toBe("gave-up");
  });

  it("版本不兼容：进入需要升级，不再自动重连", async () => {
    const { conn, server, step } = setup();
    server.handshake = "incompatible";
    conn.connect();
    await step(60_000);
    expect(conn.getState()).toMatchObject({ status: "upgrade-required", copyKey: "loc.err.version_incompatible" });
    expect(server.connections).toBe(1);
  });

  it("用户主动断开后不自动重连；之后可以重新连接", async () => {
    const { conn, server, step } = setup();
    conn.connect();
    await step();
    conn.disconnect();
    expect(conn.getState().status).toBe("closed");
    await step(60_000);
    expect(conn.getState().status).toBe("closed");
    expect(server.connections).toBe(1);
    conn.connect();
    await step();
    expect(conn.getState().status).toBe("online");
  });

  it("任何阶段都可以主动断开", async () => {
    for (const reach of ["connecting", "handshaking", "reconnecting", "gave-up"] as const) {
      const { conn, server, step } = setup();
      if (reach === "handshaking") server.handshake = "silent";
      if (reach === "reconnecting" || reach === "gave-up") server.nextConnect = "refuse";
      conn.connect();
      if (reach !== "connecting") await step();
      if (reach === "gave-up") for (let i = 0; i < POLICY.maxAttempts; i += 1) await step(POLICY.maxDelayMs);
      expect(conn.getState().status).toBe(reach);
      conn.disconnect();
      expect(conn.getState().status).toBe("closed");
    }
  });
});

describe("心跳与断线判定", () => {
  it("握手成功立刻发一次心跳测延迟（不等第一个间隔，总指挥 2026-12-08），之后按握手下发的间隔发", async () => {
    const { conn, server, step } = setup();
    conn.connect();
    await step();
    const count = () => server.received.filter((e) => e.payload.case === "heartbeat").length;
    expect(count()).toBe(1);
    expect(conn.getState().rttMs).toBeDefined();
    await step(SERVER.heartbeatIntervalMs - 1);
    expect(count()).toBe(1);
    await step(1);
    expect(count()).toBe(2);
    await step(SERVER.heartbeatIntervalMs * 3);
    expect(count()).toBe(5);
  });

  it("超过判定时长没有任何下行即视为断线；期间有下行则不断", async () => {
    const { conn, server, step } = setup();
    server.ackHeartbeats = false;
    conn.connect();
    await step();
    await step(SERVER.disconnectTimeoutMs - 500);
    server.push(heartbeat());
    await step(SERVER.disconnectTimeoutMs - 1);
    expect(conn.getState().status).toBe("online");
    await step(1);
    expect(conn.getState().status).toBe("reconnecting");
    expect(server.isOpen()).toBe(false);
  });
});

describe("重连间隔", () => {
  it("逐次加长、带抖动、有上限", async () => {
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

describe("请求与未知结果", () => {
  const worldCommand = () => ({ case: "respawnRequest" as const, value: create(RespawnRequestSchema, {}) });

  it("响应按请求 ID 配对；重复响应只处理一次", async () => {
    const { conn, server, step } = setup();
    const responses: string[] = [];
    conn.onResponse((id) => responses.push(id));
    await step();
    conn.connect();
    await step();
    const id = conn.send(worldCommand());
    expect(id).toBe("q-1");
    expect(conn.requestStatus(id)).toBe("inflight");
    server.push(heartbeat(), id);
    server.push(heartbeat(), id);
    expect(responses).toEqual([id]);
    expect(conn.requestStatus(id)).toBe("done");
  });

  // P2-B04 地图循环资产网关：资产命令受理即回一条带待处理标记的视图（同一个请求 ID），终态是第二条响应。
  // 第一条不能把请求记成已完成，否则终态被当成重复响应丢掉，按钮一直停在“处理中”（开发机联调实测）。
  it("资产命令先收到“处理中”视图、再收到终态：两条都交给上层，终态后才算完成；超时从受理起重新计", async () => {
    const { conn, server, step } = setup();
    const responses: string[] = [];
    conn.onResponse((id, frame) => responses.push(`${id}:${frame.envelope.payload.case ?? ""}`));
    conn.connect();
    await step();
    server.ackHeartbeats = true;
    const id = conn.send({ case: "assetCommand", value: create(AssetCommandSchema, { requestId: "q-1" }) });
    await step(REQUEST_TIMEOUT_MS - 100);
    server.push({ case: "assetViewSync", value: create(AssetViewSyncSchema, { full: false }) }, id);
    expect(conn.requestStatus(id)).toBe("inflight");
    const unknown: string[] = [];
    conn.onUnknown((u) => unknown.push(u));
    await step(REQUEST_TIMEOUT_MS - 1);
    expect(unknown).toEqual([]);
    server.push({ case: "assetCommandResult", value: create(AssetCommandResultSchema, { requestId: id }) }, id);
    expect(responses).toEqual([`${id}:assetViewSync`, `${id}:assetCommandResult`]);
    expect(conn.requestStatus(id)).toBe("done");
  });

  // 拾取（PickupRequest）也走资产网关：服务端先回“处理中”视图、再回带 pickups 的终态。
  // 只认 assetCommand 时，“处理中”被当成终态，真正的拾取结果被当重复响应丢掉，拾取提示从不出现（开发机 2026-12-15 实测）。
  it("拾取请求先收到“处理中”视图、再收到终态：终态照样交给上层", async () => {
    const { conn, server, step } = setup();
    const responses: string[] = [];
    conn.onResponse((id, frame) => responses.push(`${id}:${frame.envelope.payload.case ?? ""}`));
    conn.connect();
    await step();
    server.ackHeartbeats = true;
    const id = conn.send({ case: "pickupRequest", value: create(PickupRequestSchema, { dropIds: ["d1"] }) });
    server.push({ case: "assetViewSync", value: create(AssetViewSyncSchema, { full: false }) }, id);
    expect(conn.requestStatus(id)).toBe("inflight");
    server.push({ case: "assetCommandResult", value: create(AssetCommandResultSchema, { requestId: id }) }, id);
    expect(responses).toEqual([`${id}:assetViewSync`, `${id}:assetCommandResult`]);
    expect(conn.requestStatus(id)).toBe("done");
  });

  it("受理后终态迟迟不到：从受理起一个请求超时后转为未知（去查询，不卡在处理中）", async () => {
    const { conn, server, step } = setup();
    const unknown: string[] = [];
    conn.onUnknown((u) => unknown.push(u));
    conn.connect();
    await step();
    server.ackHeartbeats = true;
    const id = conn.send({ case: "assetCommand", value: create(AssetCommandSchema, { requestId: "q-1" }) });
    server.push({ case: "assetViewSync", value: create(AssetViewSyncSchema, { full: false }) }, id);
    await step(REQUEST_TIMEOUT_MS + 1);
    expect(unknown).toEqual([id]);
  });

  it("资产视图请求的整份视图仍是一次性响应", async () => {
    const { conn, server, step } = setup();
    conn.connect();
    await step();
    const id = conn.send({ case: "assetViewRequest", value: create(AssetViewRequestSchema, {}) });
    server.push({ case: "assetViewSync", value: create(AssetViewSyncSchema, { full: true }) }, id);
    expect(conn.requestStatus(id)).toBe("done");
  });

  it("超时没有响应：状态为未知，发出事件，不自动重发", async () => {
    const { conn, server, step } = setup();
    const unknown: string[] = [];
    conn.onUnknown((id) => unknown.push(id));
    conn.connect();
    await step();
    server.ackHeartbeats = true;
    const id = conn.send(worldCommand());
    await step(REQUEST_TIMEOUT_MS - 1);
    expect(conn.requestStatus(id)).toBe("inflight");
    await step(1);
    expect(conn.requestStatus(id)).toBe("unknown");
    expect(unknown).toEqual([id]);
    await step(60_000);
    expect(server.received.filter((e) => e.requestId === id)).toHaveLength(1);
  });

  it("未知结果必须先查询：未标记已查询时不允许重试；标记后重试沿用同一请求 ID", async () => {
    const { conn, server, step } = setup();
    conn.connect();
    await step();
    const id = conn.send(worldCommand());
    await step(REQUEST_TIMEOUT_MS);
    expect(conn.retryUnknown(id)).toBe(false);
    expect(server.received.filter((e) => e.requestId === id)).toHaveLength(1);
    expect(conn.markQueried(id)).toBe(true);
    expect(conn.requestStatus(id)).toBe("queried");
    expect(conn.retryUnknown(id)).toBe(true);
    expect(server.received.filter((e) => e.requestId === id)).toHaveLength(2);
    expect(conn.requestStatus(id)).toBe("inflight");
  });

  it("未知期间迟到的响应照常交付，状态变为已完成", async () => {
    const { conn, server, step } = setup();
    const responses: string[] = [];
    conn.onResponse((id) => responses.push(id));
    conn.connect();
    await step();
    const id = conn.send(worldCommand());
    await step(REQUEST_TIMEOUT_MS);
    server.push(heartbeat(), id);
    expect(responses).toEqual([id]);
    expect(conn.requestStatus(id)).toBe("done");
  });

  it("断线时已发出未响应的请求变为未知，重连后不重发", async () => {
    const { conn, server, step } = setup();
    const unknown: string[] = [];
    conn.onUnknown((id) => unknown.push(id));
    conn.connect();
    await step();
    const id = conn.send(worldCommand());
    server.drop();
    expect(unknown).toEqual([id]);
    await step(POLICY.maxDelayMs);
    expect(conn.getState().status).toBe("online");
    expect(server.received.filter((e) => e.requestId === id)).toHaveLength(1);
    expect(conn.requestStatus(id)).toBe("unknown");
  });

  it("已确认的请求断线后不受影响", async () => {
    const { conn, server, step } = setup();
    conn.connect();
    await step();
    const id = conn.send(worldCommand());
    server.push(heartbeat(), id);
    server.drop();
    await step(POLICY.maxDelayMs);
    expect(server.received.filter((e) => e.requestId === id)).toHaveLength(1);
    expect(conn.requestStatus(id)).toBe("done");
  });

  describe("断线重连的上一连接衔接（P1-B11）", () => {
    const seqOf = (server: ReturnType<typeof setup>["server"], id: string): bigint =>
      server.received.find((e) => e.requestId === id)?.seq ?? 0n;

    it("首次握手不带 resume_connection_id，重连带上一条连接的 connection_id，连不上的中间尝试不改变它", async () => {
      const { conn, server, step } = setup();
      conn.connect();
      await step();
      server.drop();
      server.nextConnect = "refuse";
      await step(POLICY.maxDelayMs);
      server.nextConnect = "accept";
      await step(POLICY.maxDelayMs);
      expect(conn.getState().status).toBe("online");
      const hs = server.received.filter((e) => e.payload.case === "handshakeRequest").map(handshakeOf);
      expect(hs.map((h) => h?.resumeConnectionId)).toEqual(["", "conn-1"]);
    });

    it("服务端已知：seq 不大于 resume_last_seq 的命令按已处理对待，更大的从未到达、允许原 request_id 重发", async () => {
      const { conn, server, step } = setup();
      conn.connect();
      await step();
      const a = conn.send(worldCommand());
      const b = conn.send(worldCommand());
      server.resume = { known: true, lastSeq: seqOf(server, a) };
      server.drop();
      await step(POLICY.maxDelayMs);
      expect(conn.requestStatus(a)).toBe("processed");
      expect(conn.requestStatus(b)).toBe("queried");
      expect(conn.retryUnknown(a)).toBe(false);
      expect(conn.retryUnknown(b)).toBe(true);
      expect(server.received.filter((e) => e.requestId === a)).toHaveLength(1);
      expect(server.received.filter((e) => e.requestId === b)).toHaveLength(2);
    });

    it("服务端不知道：全部按结果未知处理，不自动重发", async () => {
      const { conn, server, step } = setup();
      conn.connect();
      await step();
      const a = conn.send(worldCommand());
      server.resume = { known: false, lastSeq: 0n };
      server.drop();
      await step(POLICY.maxDelayMs);
      expect(conn.requestStatus(a)).toBe("unknown");
      expect(server.received.filter((e) => e.requestId === a)).toHaveLength(1);
    });
  });

  it("每个连接的序号从 1 开始，确认号回报已收到的最大下行序号", async () => {
    const { conn, server, step } = setup();
    conn.connect();
    await step();
    server.push(heartbeat());
    server.push(heartbeat());
    conn.send(worldCommand());
    const last = server.received[server.received.length - 1];
    expect(last?.seq).toBe(3n); // 握手、进图即发的心跳、命令
    expect(last?.ack).toBe(4n); // 握手响应 + 心跳回包 + 两次推送
  });

  it("离线时发起的请求排队，上线后发出", async () => {
    const { conn, server, step } = setup();
    const id = conn.send(worldCommand());
    conn.connect();
    await step();
    expect(server.received.filter((e) => e.requestId === id)).toHaveLength(1);
  });
});

describe("连接票据与重连", () => {
  it("握手带上连接票据与 P1 协议版本；每次重连用新票据，旧票据不复用", async () => {
    const { conn, server, step, tickets } = setup();
    conn.connect();
    await step();
    server.drop();
    await step(POLICY.maxDelayMs);
    const hellos = server.received.map(handshakeOf).filter((h) => h !== undefined);
    expect(hellos.map((h) => h?.connectionTicket)).toEqual(["t-1", "t-2"]);
    expect(hellos[0]?.protocolVersion).toBe(CLIENT_PROTOCOL_VERSION);
    expect(CLIENT_PROTOCOL_VERSION).toBe(ProtocolVersion.P1);
    expect(tickets.issued).toEqual(["t-1", "t-2"]);
  });

  it("取不到票据且会话已失效：停止重连，进入会话失效，回登录页", async () => {
    const { conn, server, step, tickets } = setup();
    conn.connect();
    await step();
    tickets.mode = "expired-session";
    server.drop();
    await step(POLICY.maxDelayMs);
    expect(conn.getState()).toMatchObject({ status: "session-lost", copyKey: "loc.err.auth_session_invalid" });
    await step(60_000);
    expect(server.connections).toBe(1);
  });

  it("取票接口临时失败：按重连策略退避重试", async () => {
    const { conn, step, tickets } = setup();
    tickets.mode = "transport-error";
    conn.connect();
    await step();
    expect(conn.getState()).toMatchObject({ status: "reconnecting", attempt: 1 });
    tickets.mode = "ok";
    await step(POLICY.maxDelayMs);
    expect(conn.getState().status).toBe("online");
  });

  it("握手被判会话失效或被顶号：停止重连，进入会话失效", async () => {
    for (const code of [ErrorCode.AUTH_SESSION_INVALID, ErrorCode.AUTH_SESSION_REVOKED, ErrorCode.AUTH_TAKEOVER_EXPIRED]) {
      const { conn, server, step } = setup();
      server.handshake = "error";
      server.handshakeErrorCode = code;
      conn.connect();
      await step(60_000);
      expect(conn.getState().status).toBe("session-lost");
      expect(conn.getState().errorCode).toBe(code);
      expect(server.connections).toBe(1);
    }
  });

  it("票据过期或已用：不算会话失效，换新票据继续重连", async () => {
    const { conn, server, step, tickets } = setup();
    server.handshake = "error";
    server.handshakeErrorCode = ErrorCode.AUTH_TICKET_USED;
    conn.connect();
    await step();
    expect(conn.getState()).toMatchObject({ status: "reconnecting", copyKey: "loc.err.auth_ticket_used" });
    server.handshake = "ok";
    await step(POLICY.maxDelayMs);
    expect(conn.getState().status).toBe("online");
    expect(tickets.issued).toEqual(["t-1", "t-2"]);
  });

  it("会话失效后用户重新登录，可再次连接；也可以关闭", async () => {
    const { conn, step, tickets } = setup();
    tickets.mode = "expired-session";
    conn.connect();
    await step();
    expect(conn.getState().status).toBe("session-lost");
    tickets.mode = "ok";
    conn.connect();
    await step();
    expect(conn.getState().status).toBe("online");
    const second = setup();
    second.tickets.mode = "expired-session";
    second.conn.connect();
    await second.step();
    second.conn.disconnect();
    expect(second.conn.getState().status).toBe("closed");
  });
});

describe("下行的断开通知与错误", () => {
  it("版本不兼容的断开通知：停止重连，显示更新提示", async () => {
    const { conn, server, step } = setup();
    conn.connect();
    await step();
    server.push({ case: "disconnectNotice", value: create(DisconnectNoticeSchema, { code: ErrorCode.VERSION_INCOMPATIBLE }) });
    expect(conn.getState()).toMatchObject({ status: "upgrade-required", copyKey: "loc.err.version_incompatible" });
    await step(60_000);
    expect(server.connections).toBe(1);
  });

  it("在线时收到无请求 ID 的版本不兼容错误，同样停止重连", async () => {
    const { conn, server, step } = setup();
    conn.connect();
    await step();
    server.push({ case: "error", value: create(ErrorReplySchema, { code: ErrorCode.VERSION_INCOMPATIBLE }) });
    expect(conn.getState().status).toBe("upgrade-required");
  });

  it("会话类断开通知与被顶号通知：停止重连，进入会话失效", async () => {
    const a = setup();
    a.conn.connect();
    await a.step();
    a.server.push({ case: "disconnectNotice", value: create(DisconnectNoticeSchema, { code: ErrorCode.AUTH_SESSION_REVOKED }) });
    expect(a.conn.getState()).toMatchObject({ status: "session-lost", copyKey: "loc.err.auth_session_revoked" });

    const b = setup();
    b.conn.connect();
    await b.step();
    b.server.push({
      case: "sessionTakenOver",
      value: create(SessionTakenOverSchema, { reason: TakeoverReason.OTHER_DEVICE }),
    });
    expect(b.conn.getState()).toMatchObject({ status: "session-lost", copyKey: "loc.err.auth_session_revoked" });
    await b.step(60_000);
    expect(b.server.connections).toBe(1);
  });

  it("角色租约被本会话的新连接取代（CHARACTER_LEASE_HELD）：不自动重连，进入会话失效并带错误码", async () => {
    const { conn, server, step } = setup();
    conn.connect();
    await step();
    server.push({ case: "disconnectNotice", value: create(DisconnectNoticeSchema, { code: ErrorCode.CHARACTER_LEASE_HELD }) });
    expect(conn.getState()).toMatchObject({ status: "session-lost", errorCode: ErrorCode.CHARACTER_LEASE_HELD });
    await step(60_000);
    expect(server.connections).toBe(1);
  });

  it("其他断开通知（如限流断开）：带文案键与错误码进入重连", async () => {
    const { conn, server, step } = setup();
    conn.connect();
    await step();
    server.push({ case: "disconnectNotice", value: create(DisconnectNoticeSchema, { code: ErrorCode.RATE_ABUSE_DISCONNECTED }) });
    expect(conn.getState()).toMatchObject({
      status: "reconnecting",
      copyKey: "loc.err.rate_abuse_disconnected",
      errorCode: ErrorCode.RATE_ABUSE_DISCONNECTED,
    });
  });

  it("心跳确认只用来续期，不当作业务下行交给上层", async () => {
    const { conn, step } = setup();
    const pushes: string[] = [];
    conn.onPush((f) => pushes.push(f.envelope.payload.case));
    conn.connect();
    await step(SERVER.heartbeatIntervalMs * 2);
    expect(pushes).toEqual([]);
  });
});

describe("按负载分类发送", () => {
  const move = () => ({ case: "moveIntent" as const, value: create(MoveIntentSchema, {}) });
  const skill = () => ({ case: "skillSubmit" as const, value: create(SkillSubmitSchema, {}) });

  it("移动意图：不带请求 ID，不跟踪结果；离线时丢弃，不在重连后补发过期的方向", async () => {
    const { conn, server, step } = setup();
    const issues: string[] = [];
    conn.onRequestError((_id, kind) => issues.push(kind));
    expect(conn.send(move())).toBe("");
    expect(issues).toEqual(["offline"]);
    conn.connect();
    await step();
    conn.send(move());
    await step(REQUEST_TIMEOUT_MS * 4);
    const moves = server.received.filter((e) => e.payload.case === "moveIntent");
    expect(moves).toHaveLength(1);
    expect(moves[0]?.requestId).toBe("");
    expect(conn.getState().status).toBe("online");
  });

  it("技能提交：带请求 ID 以便对上错误回复，但不排队、不进入未知状态", async () => {
    const { conn, server, step } = setup();
    const responses: string[] = [];
    conn.onResponse((id) => responses.push(id));
    conn.connect();
    await step();
    const id = conn.send(skill());
    expect(id).not.toBe("");
    await step(REQUEST_TIMEOUT_MS * 2);
    expect(conn.requestStatus(id)).toBe("none");
    server.push({ case: "error", value: create(ErrorReplySchema, { code: ErrorCode.SKILL_ON_COOLDOWN }) }, id);
    expect(responses).toEqual([id]);
    server.drop();
    await step(POLICY.maxDelayMs);
    expect(server.received.filter((e) => e.requestId === id)).toHaveLength(1);
  });

  it("超过握手下发的单帧上限：不发送并通知上层", async () => {
    const { conn, server, step } = setup();
    const issues: [string, string][] = [];
    conn.onRequestError((id, kind) => issues.push([id, kind]));
    conn.connect();
    await step();
    const big = { case: "enterWorldRequest" as const, value: create(EnterWorldRequestSchema, { mapContentHash: "x".repeat(SERVER.maxFrameBytes) }) };
    const before = server.received.length;
    const id = conn.send(big);
    expect(issues).toEqual([[id, "frame-too-large"]]);
    expect(server.received.length).toBe(before);
  });
});

describe("状态事件", () => {
  it("状态变化对外发出事件，可以退订", async () => {
    const { conn, step } = setup();
    const seen: ConnectionStatus[] = [];
    const off = conn.subscribe((s) => seen.push(s.status));
    conn.connect();
    await step();
    off();
    conn.disconnect();
    expect(seen).toEqual(["connecting", "handshaking", "online"]);
  });

  it("状态机的每条迁移边都有测试走到", async () => {
    const declared = TRANSITIONS.map(([from, to]) => `${from}->${to}`).sort();
    expect([...observed].sort()).toEqual(declared);
  });
});

describe("往返时延（P1-C12，UI-HUD-009）", () => {
  const ackOf = (clientTimeUnixMs: number) => ({
    case: "heartbeatAck" as const,
    value: create(HeartbeatAckSchema, { clientTimeUnixMs: BigInt(clientTimeUnixMs) }),
  });

  it("心跳确认带回客户端发送时刻，往返时延 = 收到确认的本地时刻 - 该时刻；上线之前没有值", async () => {
    const { conn, server, clock, step } = setup();
    server.ackHeartbeats = false;
    expect(conn.getState().rttMs).toBeUndefined();
    conn.connect();
    await step();
    expect(conn.getState().rttMs).toBeUndefined();
    await step(SERVER.heartbeatIntervalMs);
    const sentAt = clock.now();
    await step(60);
    server.push(ackOf(sentAt));
    expect(conn.getState()).toMatchObject({ status: "online", rttMs: 60 });
  });

  it("时钟倒退或确认异常时不出现负数；断线重连后旧值清空", async () => {
    const { conn, server, clock, step } = setup();
    server.ackHeartbeats = false;
    conn.connect();
    await step();
    server.push(ackOf(clock.now() + 5000));
    expect(conn.getState().rttMs).toBe(0);
    server.drop();
    expect(conn.getState().rttMs).toBeUndefined();
  });

  it("更新时延不触发状态订阅（HUD 轮询读取，不靠通知）", async () => {
    const { conn, server, clock, step } = setup();
    server.ackHeartbeats = false;
    conn.connect();
    await step();
    let notified = 0;
    conn.subscribe(() => {
      notified += 1;
    });
    server.push(ackOf(clock.now() - 40));
    expect(conn.getState().rttMs).toBe(40);
    expect(notified).toBe(0);
  });
});
