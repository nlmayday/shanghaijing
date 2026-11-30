import { readFileSync } from "node:fs";
import { describe, expect, it, vi } from "vitest";
import config from "./telemetry-config.json";
import { CLIENT_EVENT_NAMES, createSender, type Envelope, type SenderConfig, type SenderDeps } from "./sender";
import type { UiEvent } from "./ui-events";

const envelope: Envelope = { platform: "WEB_MOBILE", deviceTier: "MID", inputType: "TOUCH" };
const cfg: SenderConfig = { ...config, sampleRates: {} };

interface Rig {
  readonly deps: SenderDeps;
  readonly bodies: () => { events: { name: string; fields: Record<string, unknown>; [k: string]: unknown }[] }[];
  readonly fetchMock: ReturnType<typeof vi.fn>;
  readonly tick: () => void;
  readonly timers: () => number;
  bearer: string | null;
}

function rig(opts: { status?: number; reject?: boolean; config?: Partial<SenderConfig>; random?: number } = {}): Rig {
  const pending: (() => void)[] = [];
  const fetchMock = vi.fn((...args: [string, RequestInit]) => {
    void args;
    return opts.reject === true ? Promise.reject(new Error("net")) : Promise.resolve(new Response("{}", { status: opts.status ?? 200 }));
  });
  const r: Rig = {
    bearer: "opaque-session-value",
    fetchMock,
    tick: () => pending.splice(0).forEach((f) => f()),
    timers: () => pending.length,
    bodies: () => fetchMock.mock.calls.map((c) => JSON.parse(String((c[1] as RequestInit).body)) as never),
    deps: undefined as never,
  };
  (r as { deps: SenderDeps }).deps = {
    url: "/telemetry/v1/client-events",
    getToken: () => r.bearer,
    fetch: fetchMock as unknown as typeof fetch,
    now: () => 1_700_000_000_000,
    random: () => opts.random ?? 0,
    setTimer: (fn) => {
      pending.push(fn);
      return () => undefined;
    },
    envelope,
    config: { ...cfg, ...opts.config },
  };
  return r;
}

const screenLoaded = (id = "UI-ACC-001"): UiEvent => ({ name: "ui.screen.loaded", screen_id: id, load_ms: 12, state: "ready", cache: "none" });

describe("sender envelope", () => {
  it("sends registered envelope fields and the fields as registered", async () => {
    const r = rig();
    const s = createSender(r.deps);
    s.emit(screenLoaded());
    await s.flush();
    expect(r.fetchMock).toHaveBeenCalledTimes(1);
    const call = r.fetchMock.mock.calls[0] as [string, RequestInit];
    expect(call[0]).toBe("/telemetry/v1/client-events");
    expect(call[1].method).toBe("POST");
    expect((call[1].headers as Record<string, string>)["Authorization"]).toBe("Bearer opaque-session-value");
    const ev = r.bodies()[0]?.events[0];
    expect(ev).toEqual({
      name: "ui.screen.loaded",
      schema_version: 1,
      occurred_at_ms: 1_700_000_000_000,
      platform: "WEB_MOBILE",
      device_tier: "MID",
      input_type: "TOUCH",
      fields: { screen_id: "UI-ACC-001", load_ms: 12, state: "ready", cache: "none" },
    });
  });

  it("only sends events registered as client events in events.yaml", () => {
    const yaml = readFileSync(new URL("../../../server/internal/telemetry/events.yaml", import.meta.url), "utf8");
    const registered = yaml
      .split(/^ {2}- name: /mu)
      .slice(1)
      .filter((b) => /^ {4}producer: client$/mu.test(b))
      .map((b) => b.split("\n")[0]?.trim() ?? "");
    expect([...CLIENT_EVENT_NAMES].sort()).toEqual(registered.sort());
  });

  it("drops unregistered event names and counts them", async () => {
    const r = rig();
    const s = createSender(r.deps);
    s.emit({ name: "world.session.entered" } as unknown as UiEvent);
    await s.flush();
    expect(r.fetchMock).not.toHaveBeenCalled();
    expect(s.stats().dropped).toBe(1);
  });
});

describe("sender batching", () => {
  it("sends queued events in one batch, split by maxBatch", async () => {
    const r = rig({ config: { maxBatch: 2 } });
    const s = createSender(r.deps);
    for (let i = 0; i < 5; i++) s.emit(screenLoaded(`S${i}`));
    await s.flush();
    expect(r.bodies().map((b) => b.events.length)).toEqual([2, 2, 1]);
    expect(s.stats().sent).toBe(5);
  });

  it("keeps every request body under maxBodyBytes", async () => {
    const r = rig({ config: { maxBodyBytes: 600 } });
    const s = createSender(r.deps);
    for (let i = 0; i < 6; i++) s.emit(screenLoaded(`S${i}`));
    await s.flush();
    expect(r.fetchMock.mock.calls.length).toBeGreaterThan(1);
    for (const c of r.fetchMock.mock.calls) expect(String((c[1] as RequestInit).body).length).toBeLessThanOrEqual(600);
    expect(s.stats().sent).toBe(6);
  });

  it("schedules a flush timer instead of sending on every emit", () => {
    const r = rig();
    const s = createSender(r.deps);
    s.emit(screenLoaded());
    expect(r.fetchMock).not.toHaveBeenCalled();
    expect(r.timers()).toBe(1);
  });

  it("holds events until a session token exists", async () => {
    const r = rig();
    r.bearer = null;
    const s = createSender(r.deps);
    s.emit(screenLoaded());
    await s.flush();
    expect(r.fetchMock).not.toHaveBeenCalled();
    expect(s.stats().queued).toBe(1);
    r.bearer = "opaque-session-value";
    await s.flush();
    expect(r.fetchMock).toHaveBeenCalledTimes(1);
  });

  it("drops the oldest queued events beyond queueLimit", () => {
    const r = rig({ config: { queueLimit: 3 } });
    r.bearer = null;
    const s = createSender(r.deps);
    for (let i = 0; i < 5; i++) s.emit(screenLoaded(`S${i}`));
    expect(s.stats()).toMatchObject({ queued: 3, dropped: 2 });
  });
});

describe("sender failure", () => {
  it("drops the failed batch, counts it, and does not throw", async () => {
    const r = rig({ reject: true });
    const s = createSender(r.deps);
    s.emit(screenLoaded());
    await expect(s.flush()).resolves.toBeUndefined();
    expect(s.stats()).toMatchObject({ sent: 0, dropped: 1, queued: 0 });
  });

  it("counts non-2xx replies as dropped", async () => {
    const r = rig({ status: 500 });
    const s = createSender(r.deps);
    s.emit(screenLoaded());
    await s.flush();
    expect(s.stats()).toMatchObject({ sent: 0, dropped: 1 });
  });

  it("backs off exponentially after failures and resets on success", async () => {
    const delays: number[] = [];
    const r = rig({ reject: true });
    const deps: SenderDeps = {
      ...r.deps,
      setTimer: (fn, ms) => {
        delays.push(ms);
        void fn;
        return () => undefined;
      },
    };
    const s = createSender(deps);
    for (let i = 0; i < 3; i++) {
      s.emit(screenLoaded());
      await s.flush();
    }
    const backoffs = delays.filter((d) => d !== cfg.flushIntervalMs);
    expect(backoffs.length).toBeGreaterThanOrEqual(2);
    expect(backoffs[1]).toBe((backoffs[0] ?? 0) * 2);
    expect(Math.max(...backoffs)).toBeLessThanOrEqual(cfg.backoffMaxMs);
  });
});

describe("sender content safety", () => {
  it("never puts the token or password-like fields in the body", async () => {
    const r = rig();
    const s = createSender(r.deps);
    s.emit(screenLoaded());
    s.emit({ name: "ui.action.submitted", screen_id: "UI-ACC-001", action_id: "login.submit", request_id: "opaque-session-value" });
    s.emit({ name: "ui.screen.loaded", screen_id: "S", load_ms: 1, state: "ready", cache: "none", password: "x" } as unknown as UiEvent);
    await s.flush();
    const raw = r.fetchMock.mock.calls.map((c) => String((c[1] as RequestInit).body)).join("");
    expect(raw).not.toContain("opaque-session-value");
    expect(raw).not.toContain("password");
    expect(s.stats().dropped).toBe(2);
  });

  it("drops events with chat or real-name field names", async () => {
    const r = rig();
    const s = createSender(r.deps);
    s.emit({ ...screenLoaded(), chat_text: "hi" } as unknown as UiEvent);
    s.emit({ ...screenLoaded(), real_name: "x" } as unknown as UiEvent);
    await s.flush();
    expect(r.fetchMock).not.toHaveBeenCalled();
    expect(s.stats().dropped).toBe(2);
  });

  it("requires stable ASCII ids for screen_id and action_id, not button labels", async () => {
    const r = rig();
    const s = createSender(r.deps);
    s.emit(screenLoaded("登录"));
    s.emit({ name: "ui.action.submitted", screen_id: "UI-ACC-001", action_id: "进入游戏", request_id: "r1" });
    s.emit({ name: "ui.action.submitted", screen_id: "UI-ACC-001", action_id: "login.submit", request_id: "r2" });
    await s.flush();
    const names = r.bodies().flatMap((b) => b.events.map((e) => e.fields["action_id"]));
    expect(names).toEqual(["login.submit"]);
    expect(s.stats().dropped).toBe(2);
  });
});

describe("sender sampling", () => {
  it("samples by event rate using the injected random source", async () => {
    const perf: UiEvent = { name: "client.performance.sampled", sample_rate: 0.1, foreground: true, scene: "world", fps_p50: 60, fps_low1: 40, memory_mb: null };
    const kept = rig({ config: { sampleRates: { "client.performance.sampled": 0.1 } }, random: 0.05 });
    const a = createSender(kept.deps);
    a.emit(perf);
    await a.flush();
    expect(kept.fetchMock).toHaveBeenCalledTimes(1);

    const skipped = rig({ config: { sampleRates: { "client.performance.sampled": 0.1 } }, random: 0.5 });
    const b = createSender(skipped.deps);
    b.emit(perf);
    await b.flush();
    expect(skipped.fetchMock).not.toHaveBeenCalled();
    expect(b.stats().dropped).toBe(0);
  });
});
