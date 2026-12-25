import { create } from "@bufbuild/protobuf";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  CharacterSummarySchema,
  ConfirmTakeoverResponseSchema,
  CharacterDeleteViewSchema,
  CharacterLifecycleSchema,
  CreateCharacterResponseSchema,
  DeleteCharacterResponseSchema,
  GetCharacterDeleteViewResponseSchema,
  ListCharacterLifecyclesResponseSchema,
  ListCharactersResponseSchema,
  LoginOutcome,
  LoginResponseSchema,
  LogoutResponseSchema,
  RegisterResponseSchema,
  GetRegistrationAgreementResponseSchema,
  RestoreCharacterResponseSchema,
  ReverifyIdentityResponseSchema,
  SelectCharacterResponseSchema,
  type SelectCharacterResponse,
  ListAnnouncementsResponseSchema,
  ListServersResponseSchema,
} from "../../gen/shj/v1/account_pb";
import { ErrorCode } from "../../gen/shj/v1/errors_pb";
import { CharacterLifecycleState } from "../../protocol/lifecycle-json";
import type { AccountClient, Result } from "./client";
import { makeAccountError } from "./errors";
import { createAccountStore, type SessionStorageLike } from "./store";

const TOK = "SECRET-TOKEN";
const ok = <T,>(value: T): Result<T> => ({ ok: true, value });
const fail = <T,>(code: ErrorCode): Result<T> => ({ ok: false, error: makeAccountError(code, [], false) });

function memoryStorage(): SessionStorageLike & { readonly data: Map<string, string> } {
  const data = new Map<string, string>();
  return {
    data,
    getItem: (k) => data.get(k) ?? null,
    setItem: (k, v) => void data.set(k, v),
    removeItem: (k) => void data.delete(k),
  };
}

function fakeClient(over: Partial<AccountClient> = {}): AccountClient {
  return {
    register: async () => ok(create(RegisterResponseSchema, { accountId: "a1" })),
    registrationAgreement: async () => ok(create(GetRegistrationAgreementResponseSchema, { agreementVersion: 1, documentKey: "loc.agreement.v1.body" })),
    listServers: async () => ok(create(ListServersResponseSchema, { servers: [{ serverId: "server_qingqiu" }] })),
    listAnnouncements: async () => ok(create(ListAnnouncementsResponseSchema, {})),
    login: async () =>
      ok(
        create(LoginResponseSchema, {
          outcome: LoginOutcome.READY,
          accountId: "a1",
          sessionToken: TOK,
          sessionExpiresAtUnixMs: 9_000_000n,
        }),
      ),
    logout: async () => ok(create(LogoutResponseSchema, {})),
    listCharacters: async () =>
      ok(
        create(ListCharactersResponseSchema, {
          characters: [create(CharacterSummarySchema, { characterId: "c1", name: "甲" })],
          slotCount: 3,
          openClassIds: ["sword"],
        }),
      ),
    createCharacter: async () =>
      ok(create(CreateCharacterResponseSchema, { character: create(CharacterSummarySchema, { characterId: "c2" }) })),
    selectCharacter: async () =>
      ok(create(SelectCharacterResponseSchema, { connectionTicket: "TICKET", ticketExpiresAtUnixMs: 5n, gatewayPath: "/ws" })),
    confirmTakeover: async () =>
      ok(create(ConfirmTakeoverResponseSchema, { sessionToken: "NEW-TOKEN", sessionExpiresAtUnixMs: 9_500_000n })),
    listCharacterLifecycles: async () => ok(create(ListCharacterLifecyclesResponseSchema, {})),
    getDeleteView: async () => ok(create(GetCharacterDeleteViewResponseSchema, { view: create(CharacterDeleteViewSchema, { characterId: "c1", name: "甲" }) })),
    reverifyIdentity: async () => ok(create(ReverifyIdentityResponseSchema, { reverifyToken: "RV-TOKEN", expiresAtUnixMs: 9_000_000n })),
    deleteCharacter: async () =>
      ok(create(DeleteCharacterResponseSchema, { lifecycle: create(CharacterLifecycleSchema, { characterId: "c1", state: CharacterLifecycleState.PENDING_DELETE, purgeAtUnixMs: 8_000_000n }) })),
    restoreCharacter: async () =>
      ok(
        create(RestoreCharacterResponseSchema, {
          lifecycle: create(CharacterLifecycleSchema, { characterId: "c1", state: CharacterLifecycleState.ACTIVE }),
          character: create(CharacterSummarySchema, { characterId: "c1", name: "甲" }),
        }),
      ),
    ...over,
  };
}

function mk(over: Partial<AccountClient> = {}, storage?: SessionStorageLike) {
  let n = 0;
  return createAccountStore({
    client: fakeClient(over),
    now: () => 1_000_000,
    ...(storage ? { storage } : {}),
    newRequestId: () => `req-${(n += 1)}`,
  });
}

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe("账号状态层：登录与注册", () => {
  it("注册成功不建立会话", async () => {
    const s = mk();
    expect(await s.register("a", "b", 1)).toBe(true);
    expect(s.get().session.status).toBe("anonymous");
    expect(s.get().operation).toEqual({ status: "done", action: "register" });
  });

  // P2-B18：注册带上玩家同意的协议版本；协议在注册页打开时取。
  it("注册把协议版本传给接口", async () => {
    const register = vi.fn(async () => ok(create(RegisterResponseSchema, { accountId: "a1" })));
    const s = mk({ register });
    await s.register("a", "b", 7);
    expect(register).toHaveBeenCalledWith("a", "b", 7);
  });

  it("取注册协议：成功给版本与正文键，失败给 null", async () => {
    expect(await mk().registrationAgreement()).toEqual({ version: 1, documentKey: "loc.agreement.v1.body" });
    const failing = mk({ registrationAgreement: async () => fail(ErrorCode.UNAVAILABLE) });
    expect(await failing.registrationAgreement()).toBeNull();
  });

  it("登录成功建立会话，过期时间转为数字毫秒", async () => {
    const s = mk();
    expect(await s.login("a", "b")).toBe(true);
    expect(s.get().session).toEqual({
      status: "authenticated",
      accountId: "a1",
      token: TOK,
      expiresAtMs: 9_000_000,
    });
  });

  it("登录失败：会话保持匿名，操作状态带错误状态", async () => {
    const s = mk({ login: async () => fail(ErrorCode.AUTH_INVALID_CREDENTIALS) });
    expect(await s.login("a", "b")).toBe(false);
    expect(s.get().session.status).toBe("anonymous");
    const op = s.get().operation;
    expect(op.status === "failed" && op.error.kind).toBe("invalid-credentials");
  });

  it("需要顶号：进入 takeover-pending，不建立会话；确认后得到新会话", async () => {
    const s = mk({
      login: async () =>
        ok(
          create(LoginResponseSchema, {
            outcome: LoginOutcome.TAKEOVER_REQUIRED,
            accountId: "a1",
            takeoverToken: "TK",
            takeoverExpiresAtUnixMs: 2_000_000n,
          }),
        ),
    });
    await s.login("a", "b");
    expect(s.get().session).toMatchObject({ status: "takeover-pending", takeoverToken: "TK" });
    expect(await s.confirmTakeover(true)).toBe(true);
    expect(s.get().session).toMatchObject({ status: "authenticated", token: "NEW-TOKEN", expiresAtMs: 9_500_000 });
  });

  it("取消顶号：回到匿名", async () => {
    const s = mk({
      login: async () =>
        ok(create(LoginResponseSchema, { outcome: LoginOutcome.TAKEOVER_REQUIRED, accountId: "a1", takeoverToken: "TK" })),
      confirmTakeover: async () => ok(create(ConfirmTakeoverResponseSchema, {})),
    });
    await s.login("a", "b");
    expect(await s.confirmTakeover(false)).toBe(true);
    expect(s.get().session.status).toBe("anonymous");
  });

  it("顶号确认过期：回到匿名并报 takeover-expired", async () => {
    const s = mk({
      login: async () =>
        ok(create(LoginResponseSchema, { outcome: LoginOutcome.TAKEOVER_REQUIRED, accountId: "a1", takeoverToken: "TK" })),
      confirmTakeover: async () => fail(ErrorCode.AUTH_TAKEOVER_EXPIRED),
    });
    await s.login("a", "b");
    expect(await s.confirmTakeover(true)).toBe(false);
    expect(s.get().session.status).toBe("anonymous");
    const op = s.get().operation;
    expect(op.status === "failed" && op.error.kind).toBe("takeover-expired");
  });
});

describe("账号状态层：重复点击", () => {
  it("登录等待期间重复调用只发一次请求，且得到同一结果", async () => {
    let release: () => void = () => undefined;
    const gate = new Promise<void>((r) => (release = r));
    const login = vi.fn(async () => {
      await gate;
      return fakeClient().login("a", "b");
    });
    const s = mk({ login });
    const p1 = s.login("a", "b");
    const p2 = s.login("a", "b");
    const p3 = s.login("a", "b");
    expect(s.get().operation).toEqual({ status: "pending", action: "login" });
    release();
    expect(await Promise.all([p1, p2, p3])).toEqual([true, true, true]);
    expect(login).toHaveBeenCalledTimes(1);
  });

  it("完成之后可以再次发起", async () => {
    const login = vi.fn(async () => fail<never>(ErrorCode.AUTH_INVALID_CREDENTIALS));
    const s = mk({ login });
    await s.login("a", "b");
    await s.login("a", "b");
    expect(login).toHaveBeenCalledTimes(2);
  });

  it("创建角色重复点击只发一次；失败重试沿用同一 request_id", async () => {
    const ids: (string | undefined)[] = [];
    let first = true;
    const createCharacter: AccountClient["createCharacter"] = async (_i, requestId) => {
      ids.push(requestId);
      if (first) {
        first = false;
        return { ok: false, error: makeAccountError(ErrorCode.TIMEOUT, [], true) };
      }
      return ok(create(CreateCharacterResponseSchema, { character: create(CharacterSummarySchema, { characterId: "c2" }) }));
    };
    const s = mk({ createCharacter });
    await s.login("a", "b");
    const input = { name: "n", classId: "sword", presetId: "p" };
    const [x, y] = await Promise.all([s.createCharacter(input), s.createCharacter(input)]);
    expect([x, y]).toEqual([false, false]);
    expect(ids).toHaveLength(1);
    expect(await s.createCharacter(input)).toBe(true);
    expect(ids[1]).toBe(ids[0]);
  });
});

describe("账号状态层：角色列表与选择", () => {
  it("刷新角色列表得到 ready 状态", async () => {
    const s = mk();
    await s.login("a", "b");
    expect(await s.refreshCharacters()).toBe(true);
    const r = s.get().roster;
    expect(r.status === "ready" && r.characters.map((c) => c.characterId)).toEqual(["c1"]);
    expect(r.status === "ready" && r.slotCount).toBe(3);
    expect(r.status === "ready" && r.openClassIds).toEqual(["sword"]);
  });

  it("创建角色成功后角色列表追加新角色", async () => {
    const s = mk();
    await s.login("a", "b");
    await s.refreshCharacters();
    expect(await s.createCharacter({ name: "n", classId: "sword", presetId: "p" })).toBe(true);
    const r = s.get().roster;
    expect(r.status === "ready" && r.characters.map((c) => c.characterId)).toEqual(["c1", "c2"]);
  });

  it("创建角色失败带字段错误状态，列表不变", async () => {
    const s = mk({ createCharacter: async () => fail(ErrorCode.CHARACTER_NAME_TAKEN) });
    await s.login("a", "b");
    await s.refreshCharacters();
    expect(await s.createCharacter({ name: "n", classId: "sword", presetId: "p" })).toBe(false);
    const op = s.get().operation;
    expect(op.status === "failed" && op.error.kind).toBe("name-taken");
    const r = s.get().roster;
    expect(r.status === "ready" && r.characters).toHaveLength(1);
  });

  it("选择角色得到一次性连接票据，takeTicket 取走后清除", async () => {
    const s = mk();
    await s.login("a", "b");
    expect(await s.selectCharacter("c1")).toBe(true);
    expect(s.get().pendingTicket?.ticket).toBe("TICKET");
    expect(s.takeTicket()).toEqual({ ticket: "TICKET", expiresAtMs: 5, gatewayPath: "/ws" });
    expect(s.get().pendingTicket).toBeNull();
    expect(s.takeTicket()).toBeNull();
  });

  it("选择角色遇到 CHARACTER_ONLINE：失败状态为 character，会话保留", async () => {
    const s = mk({ selectCharacter: async () => fail(ErrorCode.CHARACTER_ONLINE) });
    await s.login("a", "b");
    expect(await s.selectCharacter("c1")).toBe(false);
    expect(s.get().session.status).toBe("authenticated");
  });

  describe("选角遇到 AUTH_CHARACTER_SETTLING（DEC-2026-132）", () => {
    const ticket = () =>
      ok(create(SelectCharacterResponseSchema, { connectionTicket: "TICKET", ticketExpiresAtUnixMs: 5n, gatewayPath: "/ws" }));

    function settlingStore(replies: () => Result<SelectCharacterResponse>, requestTimeoutMs?: number) {
      const delays: number[] = [];
      let calls = 0;
      const s = createAccountStore({
        client: fakeClient({
          selectCharacter: async () => {
            calls += 1;
            return replies();
          },
        }),
        now: () => 1_000_000,
        newRequestId: () => "req",
        sleep: async (ms) => void delays.push(ms),
        ...(requestTimeoutMs === undefined ? {} : { requestTimeoutMs: () => requestTimeoutMs }),
      });
      return { s, delays, calls: () => calls };
    }

    it("稍后自动重试，间隔递增，成功后拿到票据", async () => {
      let n = 0;
      const { s, delays } = settlingStore(() => ((n += 1) <= 3 ? fail(ErrorCode.AUTH_CHARACTER_SETTLING) : ticket()));
      await s.login("a", "b");
      expect(await s.selectCharacter("c1")).toBe(true);
      expect(delays).toHaveLength(3);
      expect(delays[1]).toBeGreaterThan(delays[0] as number);
      expect(delays[2]).toBeGreaterThanOrEqual(delays[1] as number);
      expect(s.get().pendingTicket?.ticket).toBe("TICKET");
    });

    it("重试期间操作状态一直是进行中", async () => {
      let n = 0;
      let during: string | null = null;
      const delays: number[] = [];
      const s = createAccountStore({
        client: fakeClient({ selectCharacter: async () => ((n += 1) === 1 ? fail(ErrorCode.AUTH_CHARACTER_SETTLING) : ticket()) }),
        now: () => 1_000_000,
        newRequestId: () => "req",
        sleep: async (ms) => {
          delays.push(ms);
          during = s.get().operation.status;
        },
      });
      await s.login("a", "b");
      await s.selectCharacter("c1");
      expect(during).toBe("pending");
    });

    it("总等待不超过 request_timeout_ms 的两倍，超时提示角色正在退出并停止重试", async () => {
      const { s, delays, calls } = settlingStore(() => fail(ErrorCode.AUTH_CHARACTER_SETTLING), 1000);
      await s.login("a", "b");
      expect(await s.selectCharacter("c1")).toBe(false);
      const total = delays.reduce((a, b) => a + b, 0);
      expect(total).toBeLessThanOrEqual(2000);
      expect(total).toBeGreaterThan(0);
      expect(calls()).toBe(delays.length + 1);
      const op = s.get().operation;
      expect(op.status === "failed" && op.error.kind).toBe("settling-timeout");
      expect(op.status === "failed" && op.error.copyKey).toBe("loc.err.auth_character_settling_timeout");
      expect(s.get().session.status).toBe("authenticated");
    });

    it("握手后记下的 request_timeout_ms 立即生效", async () => {
      const { s, delays } = settlingStore(() => fail(ErrorCode.AUTH_CHARACTER_SETTLING));
      s.noteRequestTimeoutMs(500);
      await s.login("a", "b");
      await s.selectCharacter("c1");
      expect(delays.reduce((a, b) => a + b, 0)).toBeLessThanOrEqual(1000);
    });

    it("其他错误不重试", async () => {
      const { s, delays, calls } = settlingStore(() => fail(ErrorCode.CHARACTER_ONLINE));
      await s.login("a", "b");
      expect(await s.selectCharacter("c1")).toBe(false);
      expect(delays).toEqual([]);
      expect(calls()).toBe(1);
    });
  });

  it("会话失效类错误清空会话、角色列表与票据", async () => {
    const s = mk({ listCharacters: async () => fail(ErrorCode.AUTH_SESSION_REVOKED) });
    await s.login("a", "b");
    expect(await s.refreshCharacters()).toBe(false);
    expect(s.get().session.status).toBe("anonymous");
    expect(s.get().roster.status).toBe("idle");
    const op = s.get().operation;
    expect(op.status === "failed" && op.error.kind).toBe("session-expired");
  });

  it("未登录时需要会话的操作不发请求，直接得到 session-expired", async () => {
    const list = vi.fn(fakeClient().listCharacters);
    const s = mk({ listCharacters: list });
    expect(await s.refreshCharacters()).toBe(false);
    expect(list).not.toHaveBeenCalled();
  });
});

describe("账号状态层：退出", () => {
  it("退出清空会话与角色列表；请求失败时本地同样清空", async () => {
    const s = mk({ logout: async () => fail(ErrorCode.UNAVAILABLE) });
    await s.login("a", "b");
    await s.refreshCharacters();
    await s.logout();
    expect(s.get().session.status).toBe("anonymous");
    expect(s.get().roster.status).toBe("idle");
  });
});

describe("账号状态层：会话在别处结束（被顶号、登录失效，P1-C14 第 16 步）", () => {
  it("endSession 只在本地清空会话、角色列表与存储，不发请求", async () => {
    const logout = vi.fn(async () => ok(create(LogoutResponseSchema, {})));
    const storage = memoryStorage();
    const s = mk({ logout }, storage);
    await s.login("a", "b");
    await s.refreshCharacters();
    s.endSession();
    expect(s.get().session.status).toBe("anonymous");
    expect(s.get().roster.status).toBe("idle");
    expect(storage.data.size).toBe(0);
    expect(logout).not.toHaveBeenCalled();
  });
});

describe("账号状态层：令牌只在内存与会话存储", () => {
  it("登录后令牌写入会话存储；退出后删除", async () => {
    const storage = memoryStorage();
    const s = mk({}, storage);
    await s.login("a", "b");
    expect([...storage.data.values()].join("|")).toContain("SECRET-TOKEN");
    await s.logout();
    expect(storage.data.size).toBe(0);
  });

  it("不写 localStorage", async () => {
    const setItem = vi.fn();
    vi.stubGlobal("localStorage", { setItem, getItem: vi.fn(), removeItem: vi.fn() });
    const s = mk();
    await s.login("a", "b");
    await s.logout();
    expect(setItem).not.toHaveBeenCalled();
  });

  it("restore 从会话存储恢复未过期会话；过期或损坏的丢弃", () => {
    const fresh = memoryStorage();
    fresh.setItem("shj.account.session", JSON.stringify({ accountId: "a1", token: "T", expiresAtMs: 2_000_000 }));
    const a = mk({}, fresh);
    a.restore();
    expect(a.get().session).toMatchObject({ status: "authenticated", token: "T" });

    const stale = memoryStorage();
    stale.setItem("shj.account.session", JSON.stringify({ accountId: "a1", token: "T", expiresAtMs: 10 }));
    const b = mk({}, stale);
    b.restore();
    expect(b.get().session.status).toBe("anonymous");
    expect(stale.data.size).toBe(0);

    const bad = memoryStorage();
    bad.setItem("shj.account.session", "{oops");
    const c = mk({}, bad);
    c.restore();
    expect(c.get().session.status).toBe("anonymous");
  });

  it("顶号确认令牌只在内存，不进会话存储", async () => {
    const storage = memoryStorage();
    const s = mk(
      { login: async () => ok(create(LoginResponseSchema, { outcome: LoginOutcome.TAKEOVER_REQUIRED, accountId: "a1", takeoverToken: "TK-SECRET" })) },
      storage,
    );
    await s.login("a", "b");
    expect([...storage.data.values()].join("|")).not.toContain("TK-SECRET");
  });

  it("日志与埋点快照不含令牌、票据和密码；状态层不调用 console", async () => {
    const spies = (["log", "info", "warn", "error", "debug"] as const).map((m) => vi.spyOn(console, m));
    const s = mk();
    await s.login("alice", "pw-secret");
    await s.selectCharacter("c1");
    const dump = JSON.stringify(s.redacted());
    for (const secret of ["SECRET-TOKEN", "TICKET", "pw-secret"]) expect(dump).not.toContain(secret);
    expect(dump).toContain("authenticated");
    for (const spy of spies) expect(spy).not.toHaveBeenCalled();
  });
});

describe("账号状态层：订阅", () => {
  it("状态变化通知订阅者，退订后不再通知", async () => {
    const s = mk();
    const fn = vi.fn();
    const off = s.subscribe(fn);
    await s.login("a", "b");
    expect(fn).toHaveBeenCalled();
    const n = fn.mock.calls.length;
    off();
    await s.logout();
    expect(fn.mock.calls.length).toBe(n);
  });
});

const pending = (id: string, purge = 8_000_000n) =>
  create(CharacterLifecycleSchema, { characterId: id, state: CharacterLifecycleState.PENDING_DELETE, purgeAtUnixMs: purge });

describe("账号状态层：角色删除与恢复（P2-B16）", () => {
  it("刷新角色列表时并行取生命周期，按角色 ID 存下", async () => {
    const s = mk({ listCharacterLifecycles: async () => ok(create(ListCharacterLifecyclesResponseSchema, { lifecycles: [pending("c1")] })) });
    await s.login("a", "b");
    expect(await s.refreshCharacters()).toBe(true);
    expect(s.get().lifecycles["c1"]?.purgeAtUnixMs).toBe(8_000_000n);
  });

  it("生命周期取不到：角色列表整体报错，可重试，不会把回收期角色当成正常角色", async () => {
    const s = mk({ listCharacterLifecycles: async () => fail(ErrorCode.UNAVAILABLE) });
    await s.login("a", "b");
    expect(await s.refreshCharacters()).toBe(false);
    expect(s.get().roster.status).toBe("error");
  });

  it("取删除视图：成功返回视图；失败返回 null，操作状态带错误", async () => {
    const s = mk();
    await s.login("a", "b");
    expect((await s.loadDeleteView("c1"))?.name).toBe("甲");
    const bad = mk({ getDeleteView: async () => fail(ErrorCode.CHARACTER_PENDING_DELETE) });
    await bad.login("a", "b");
    expect(await bad.loadDeleteView("c1")).toBeNull();
    const op = bad.get().operation;
    expect(op.status === "failed" && op.action === "delete-view" && op.error.code).toBe(ErrorCode.CHARACTER_PENDING_DELETE);
  });

  it("删除：先用口令换令牌，再带令牌、角色名和 request_id 删除；成功后角色进入回收期", async () => {
    const reverify = vi.fn(fakeClient().reverifyIdentity);
    const del = vi.fn(fakeClient().deleteCharacter);
    const s = mk({ reverifyIdentity: reverify, deleteCharacter: del });
    await s.login("a", "b");
    await s.refreshCharacters();
    expect(await s.deleteCharacter({ characterId: "c1", confirmName: "甲", password: "pw-secret" }, "req-del")).toBe(true);
    expect(reverify).toHaveBeenCalledWith("pw-secret", "c1");
    expect(del).toHaveBeenCalledWith({ characterId: "c1", confirmName: "甲", reverifyToken: "RV-TOKEN" }, "req-del");
    expect(s.get().lifecycles["c1"]?.state).toBe(CharacterLifecycleState.PENDING_DELETE);
  });

  it("口令不对：不发删除请求，错误是口令错误", async () => {
    const del = vi.fn(fakeClient().deleteCharacter);
    const s = mk({ reverifyIdentity: async () => fail(ErrorCode.AUTH_INVALID_CREDENTIALS), deleteCharacter: del });
    await s.login("a", "b");
    expect(await s.deleteCharacter({ characterId: "c1", confirmName: "甲", password: "x" }, "r")).toBe(false);
    expect(del).not.toHaveBeenCalled();
    const op = s.get().operation;
    expect(op.status === "failed" && op.action === "delete" && op.error.kind).toBe("invalid-credentials");
  });

  it("令牌被拒（过期或已用）：报 AUTH_REVERIFY_REQUIRED，角色状态不变；再次提交会重新换令牌", async () => {
    let n = 0;
    const reverify = vi.fn(async () => ok(create(ReverifyIdentityResponseSchema, { reverifyToken: `RV-${(n += 1)}` })));
    const del = vi
      .fn<AccountClient["deleteCharacter"]>()
      .mockResolvedValueOnce(fail(ErrorCode.AUTH_REVERIFY_REQUIRED))
      .mockImplementation(fakeClient().deleteCharacter);
    const s = mk({ reverifyIdentity: reverify, deleteCharacter: del });
    await s.login("a", "b");
    expect(await s.deleteCharacter({ characterId: "c1", confirmName: "甲", password: "p" }, "r1")).toBe(false);
    expect(s.get().lifecycles["c1"]).toBeUndefined();
    expect(await s.deleteCharacter({ characterId: "c1", confirmName: "甲", password: "p" }, "r1")).toBe(true);
    expect(del.mock.calls.map((c) => c[0].reverifyToken)).toEqual(["RV-1", "RV-2"]);
  });

  it("口令与令牌不进状态、不进脱敏快照", async () => {
    const s = mk();
    await s.login("a", "b");
    await s.deleteCharacter({ characterId: "c1", confirmName: "甲", password: "pw-secret" }, "r");
    const dump = JSON.stringify(s.redacted()) + JSON.stringify(s.get(), (_k, v: unknown) => (typeof v === "bigint" ? String(v) : v));
    expect(dump).not.toContain("pw-secret");
    expect(dump).not.toContain("RV-TOKEN");
  });

  it("恢复：成功后回到正常并换上服务端给的角色；没有空槽时错误码原样带出", async () => {
    const restore = vi.fn(fakeClient().restoreCharacter);
    const s = mk({
      listCharacterLifecycles: async () => ok(create(ListCharacterLifecyclesResponseSchema, { lifecycles: [pending("c1")] })),
      restoreCharacter: restore,
    });
    await s.login("a", "b");
    await s.refreshCharacters();
    expect(await s.restoreCharacter("c1", "req-r")).toBe(true);
    expect(restore).toHaveBeenCalledWith("c1", "req-r");
    expect(s.get().lifecycles["c1"]?.state).toBe(CharacterLifecycleState.ACTIVE);
    const bad = mk({ restoreCharacter: async () => fail(ErrorCode.CHARACTER_RESTORE_NO_SLOT) });
    await bad.login("a", "b");
    expect(await bad.restoreCharacter("c1", "r")).toBe(false);
    const op = bad.get().operation;
    expect(op.status === "failed" && op.action === "restore" && op.error.code).toBe(ErrorCode.CHARACTER_RESTORE_NO_SLOT);
  });

  it("退出登录清空生命周期", async () => {
    const s = mk({ listCharacterLifecycles: async () => ok(create(ListCharacterLifecyclesResponseSchema, { lifecycles: [pending("c1")] })) });
    await s.login("a", "b");
    await s.refreshCharacters();
    await s.logout();
    expect(s.get().lifecycles).toEqual({});
  });
});

describe("区服列表与公告（P2-B18）", () => {
  it("取到返回服务端视图，取不到返回 null；都不改会话状态", async () => {
    const store = createAccountStore({ client: fakeClient(), now: () => 0, newRequestId: () => "r" });
    expect((await store.listServers())?.servers[0]?.serverId).toBe("server_qingqiu");
    expect(await store.listAnnouncements()).not.toBeNull();
    const down = createAccountStore({ client: fakeClient({ listServers: async () => fail(ErrorCode.UNAVAILABLE), listAnnouncements: async () => fail(ErrorCode.UNAVAILABLE) }), now: () => 0, newRequestId: () => "r" });
    expect(await down.listServers()).toBeNull();
    expect(await down.listAnnouncements()).toBeNull();
    expect(down.get().session.status).toBe(store.get().session.status);
  });
});
