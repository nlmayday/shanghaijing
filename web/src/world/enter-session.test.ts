import { beforeEach, describe, expect, it } from "vitest";
import { ErrorCode } from "../gen/shj/v1/errors_pb";
import { createNetClient } from "../net/client";
import { sequentialRequestIds } from "../net/request-id";
import { createFakeClock } from "../net/testing/fake-clock";
import { createFakeServer } from "../net/testing/fake-server";
import { makeAccountError, type AccountState, type PendingTicket } from "../state/account";
import { appearance, snapshotEnvelope } from "../state/world/testing/fixtures";
import { createTicketSource, enterFromRoster, gatewayUrl, type TicketStoreLike } from "./enter-session";
import { hasHandoff, takeHandoff } from "./handoff";

beforeEach(() => {
  takeHandoff();
});

describe("网关地址", () => {
  it("接口地址为空时跟页面同源，http 换成 ws、https 换成 wss", () => {
    expect(gatewayUrl("", "/ws", "http://dev.local:5173")).toBe("ws://dev.local:5173/ws");
    expect(gatewayUrl("", "/ws", "https://play.example")).toBe("wss://play.example/ws");
  });
  it("接口地址有值时按它换协议", () => {
    expect(gatewayUrl("https://api.example", "/gw", "http://x")).toBe("wss://api.example/gw");
  });
  it("网关路径本身是 ws 或 wss 地址时原样使用；其他协议当作路径处理", () => {
    expect(gatewayUrl("", "wss://gw.example/ws", "http://x")).toBe("wss://gw.example/ws");
    expect(gatewayUrl("", "javascript:alert(1)", "http://x")).not.toMatch(/^javascript:/u);
  });
});

interface StoreScript {
  pending: PendingTicket | null;
  /** 每次 selectCharacter 之后放进待用票据的内容；null 表示这次失败。 */
  readonly next: (PendingTicket | "session-expired" | "transport")[];
}

function fakeStore(script: StoreScript) {
  const log = { selects: [] as string[], takes: 0, timeouts: [] as number[] };
  let failure: ReturnType<typeof makeAccountError> | null = null;
  const store: TicketStoreLike = {
    noteRequestTimeoutMs: (ms) => void log.timeouts.push(ms),
    get: () =>
      ({
        session: { status: "anonymous" },
        roster: { status: "idle" },
        operation: failure ? { status: "failed", action: "select", error: failure } : { status: "idle" },
        pendingTicket: script.pending,
      }) as AccountState,
    selectCharacter(id) {
      log.selects.push(id);
      const n = script.next.shift();
      failure = null;
      if (n === undefined || n === "transport") {
        failure = makeAccountError(ErrorCode.UNAVAILABLE, [], true);
        return Promise.resolve(false);
      }
      if (n === "session-expired") {
        failure = makeAccountError(ErrorCode.AUTH_SESSION_INVALID, [], false);
        return Promise.resolve(false);
      }
      script.pending = n;
      return Promise.resolve(true);
    },
    takeTicket() {
      log.takes += 1;
      const t = script.pending;
      script.pending = null;
      return t;
    },
  };
  return { store, log };
}

const ticket = (name: string, expiresAtMs = 1_000_000): PendingTicket => ({ ticket: name, expiresAtMs, gatewayPath: "/ws" });

describe("连接票据来源", () => {
  it("第一次直接用选角换到的票据，不再调接口", async () => {
    const { store, log } = fakeStore({ pending: ticket("first"), next: [] });
    const source = createTicketSource(store, "c-1", () => 0, 5000);
    expect(await source()).toBe("first");
    expect(log.selects).toEqual([]);
  });

  it("之后每次连接都重新选角换新票据（一次性票据不复用）", async () => {
    const { store, log } = fakeStore({ pending: ticket("first"), next: [ticket("second"), ticket("third")] });
    const source = createTicketSource(store, "c-1", () => 0, 5000);
    await source();
    expect(await source()).toBe("second");
    expect(await source()).toBe("third");
    expect(log.selects).toEqual(["c-1", "c-1"]);
  });

  it("待用票据临近过期时换新的", async () => {
    const { store } = fakeStore({ pending: ticket("old", 10_000), next: [ticket("fresh")] });
    const source = createTicketSource(store, "c-1", () => 6_000, 5000);
    expect(await source()).toBe("fresh");
  });

  it("会话失效返回 null；其他失败抛错（让网络层按暂时失败重连）", async () => {
    const a = fakeStore({ pending: null, next: ["session-expired"] });
    expect(await createTicketSource(a.store, "c-1", () => 0, 5000)()).toBeNull();
    const b = fakeStore({ pending: null, next: ["transport"] });
    await expect(createTicketSource(b.store, "c-1", () => 0, 5000)()).rejects.toThrow();
  });
});

describe("从选角进入", () => {
  const SERVER = { heartbeatIntervalMs: 1000, disconnectTimeoutMs: 3000, maxFrameBytes: 4096, requestTimeoutMs: 2500, correctionThresholdMm: 1000 };
  const POLICY = { baseDelayMs: 500, maxDelayMs: 4000, maxAttempts: 3, jitterRatio: 0, handshakeTimeoutMs: 2000 };

  function setup(pending: PendingTicket | null) {
    const clock = createFakeClock(1_000_000);
    const server = createFakeServer(SERVER);
    const { store, log } = fakeStore({ pending, next: [] });
    const urls: string[] = [];
    let result: Awaited<ReturnType<typeof enterFromRoster>> | null = null;
    void enterFromRoster({
      store,
      characterId: "c-1",
      baseUrl: "",
      origin: "http://dev.local",
      clientBuild: "test",
      now: () => 0,
      clock,
      createNet: (o) => {
        urls.push(o.url);
        return createNetClient({
          url: o.url,
          socket: server,
          clock,
          random: () => 0.5,
          policy: POLICY,
          requestIds: sequentialRequestIds("q"),
          clientBuild: o.clientBuild,
          acquireTicket: o.acquireTicket,
        });
      },
    }).then((r) => {
      result = r;
    });
    const step = async (): Promise<void> => {
      for (let i = 0; i < 3; i += 1) {
        for (let j = 0; j < 8; j += 1) await Promise.resolve();
        server.flush();
      }
    };
    return { server, log, urls, step, result: () => result };
  }

  it("没有待用票据：直接失败为暂不可用，不建连接", async () => {
    const s = setup(null);
    await s.step();
    expect(s.result()).toMatchObject({ ok: false, code: ErrorCode.UNAVAILABLE });
    expect(s.urls).toEqual([]);
  });

  it("握手成功后把 request_timeout_ms 交给账号层，选角重试上限据此计算", async () => {
    const s = setup(ticket("tk-1"));
    await s.step();
    expect(s.log.timeouts).toContain(2500);
  });

  it("用票据里的网关路径连接，握手带票据，收到快照后交接", async () => {
    const s = setup(ticket("tk-1"));
    await s.step();
    expect(s.urls).toEqual(["ws://dev.local/ws"]);
    const hs = s.server.received[0];
    expect(hs?.payload.case === "handshakeRequest" && hs.payload.value.connectionTicket).toBe("tk-1");
    const enter = s.server.received.find((e) => e.payload.case === "enterWorldRequest");
    expect(enter).toBeDefined();
    expect(hasHandoff()).toBe(false);
    const snap = snapshotEnvelope(5, [appearance(9n)]).payload;
    if (snap.case !== "worldSnapshot") throw new Error("fixture");
    s.server.push(snap, enter?.requestId);
    await s.step();
    expect(s.result()).toEqual({ ok: true });
    expect(takeHandoff()?.characterId).toBe("c-1");
  });
});
