import { create, toJson } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import {
  CreateCharacterResponseSchema,
  ListCharactersResponseSchema,
  LoginOutcome,
  LoginResponseSchema,
  RegisterResponseSchema,
  SelectCharacterResponseSchema,
} from "../../gen/shj/v1/account_pb";
import { ErrorCode, ErrorReplySchema } from "../../gen/shj/v1/errors_pb";
import { sequentialRequestIds } from "../../net";
import { createAccountClient } from "./client";

const PW = "pw-secret";

interface Recorded {
  readonly url: string;
  readonly headers: Record<string, string>;
  readonly body: Record<string, unknown>;
}

function setup(respond: () => Response | Promise<Response>, token: string | null = null) {
  const calls: Recorded[] = [];
  const fakeFetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
    calls.push({
      url: String(input),
      headers: { ...(init?.headers as Record<string, string>) },
      body: JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>,
    });
    return respond();
  }) as typeof fetch;
  const client = createAccountClient({
    baseUrl: "http://srv",
    fetch: fakeFetch,
    requestIds: sequentialRequestIds("r"),
    deviceId: () => "dev-1",
    clientBuild: "b-1",
    getToken: () => token,
  });
  return { client, calls };
}

const json = (body: unknown, status = 200): Response =>
  new Response(JSON.stringify(body), { status, headers: { "content-type": "application/json" } });

const errorBody = (code: ErrorCode, fieldPaths: string[] = []): unknown =>
  toJson(ErrorReplySchema, create(ErrorReplySchema, { code, detail: "d", fieldPaths }));

describe("账号接口客户端：请求", () => {
  it("注册：POST 到 AccountService 路由，带 request_id、设备与构建，不带 Authorization", async () => {
    const { client, calls } = setup(() => json(toJson(RegisterResponseSchema, create(RegisterResponseSchema, { accountId: "a1" }))));
    const res = await client.register("alice", "pw-secret", 1);
    expect(res.ok && res.value.accountId).toBe("a1");
    expect(calls[0]?.url).toBe("http://srv/shj.v1.AccountService/Register");
    expect(calls[0]?.body).toMatchObject({
      requestId: "r-1",
      accountName: "alice",
      password: PW,
      deviceId: "dev-1",
      clientBuild: "b-1",
      agreementVersion: 1,
    });
    expect(calls[0]?.headers["Authorization"]).toBeUndefined();
  });

  // P2-B18：注册页打开时取当前协议版本与正文文案键，登录前可调，不带令牌。
  it("取注册协议：POST 到 GetRegistrationAgreement，解析版本与正文键", async () => {
    const { client, calls } = setup(() => json({ agreementVersion: 3, documentKey: "loc.agreement.v3.body" }), "tok");
    const res = await client.registrationAgreement();
    expect(res.ok && res.value).toEqual(expect.objectContaining({ agreementVersion: 3, documentKey: "loc.agreement.v3.body" }));
    expect(calls[0]?.url).toBe("http://srv/shj.v1.AccountService/GetRegistrationAgreement");
    expect(calls[0]?.headers["Authorization"]).toBeUndefined();
  });

  it("登录：解析会话令牌与 int64 过期时间", async () => {
    const { client, calls } = setup(() =>
      json(
        toJson(
          LoginResponseSchema,
          create(LoginResponseSchema, {
            outcome: LoginOutcome.READY,
            accountId: "a1",
            sessionToken: "tok",
            sessionExpiresAtUnixMs: 1_700_000_000_000n,
          }),
        ),
      ),
    );
    const res = await client.login("alice", "pw");
    expect(calls[0]?.url).toBe("http://srv/shj.v1.AccountService/Login");
    expect(calls[0]?.body["deviceId"]).toBe("dev-1");
    expect(res.ok && res.value.outcome).toBe(LoginOutcome.READY);
    expect(res.ok && res.value.sessionExpiresAtUnixMs).toBe(1_700_000_000_000n);
  });

  it("需要令牌的接口把令牌放进 Authorization 头，不放消息体", async () => {
    const { client, calls } = setup(
      () => json(toJson(ListCharactersResponseSchema, create(ListCharactersResponseSchema, { slotCount: 3 }))),
      "tok-123",
    );
    const res = await client.listCharacters();
    expect(res.ok && res.value.slotCount).toBe(3);
    expect(calls[0]?.headers["Authorization"]).toBe("Bearer tok-123");
    expect(JSON.stringify(calls[0]?.body)).not.toContain("tok-123");
  });

  it("创建角色：带 request_id 与外观；显式 request_id 原样使用（重试幂等）", async () => {
    const { client, calls } = setup(
      () => json(toJson(CreateCharacterResponseSchema, create(CreateCharacterResponseSchema, {}))),
      "t",
    );
    await client.createCharacter({ name: "n", classId: "sword", presetId: "p1" });
    await client.createCharacter({ name: "n", classId: "sword", presetId: "p1" }, "fixed");
    expect(calls[0]?.body).toMatchObject({ requestId: "r-1", name: "n", classId: "sword", appearance: { presetId: "p1" } });
    expect(calls[1]?.body["requestId"]).toBe("fixed");
  });

  it("选择角色与顶号确认的请求体", async () => {
    const { client, calls } = setup(
      () => json(toJson(SelectCharacterResponseSchema, create(SelectCharacterResponseSchema, { connectionTicket: "tk" }))),
      "t",
    );
    const sel = await client.selectCharacter("c1");
    await client.confirmTakeover("tt", true);
    expect(sel.ok && sel.value.connectionTicket).toBe("tk");
    expect(calls[0]?.body).toEqual({ characterId: "c1" });
    expect(calls[1]?.url).toBe("http://srv/shj.v1.AccountService/ConfirmTakeover");
    expect(calls[1]?.body).toEqual({ takeoverToken: "tt", confirm: true });
  });
});

describe("账号接口客户端：错误", () => {
  it.each([
    [ErrorCode.AUTH_INVALID_CREDENTIALS, 401, "invalid-credentials"],
    [ErrorCode.AUTH_DEVICE_RATE_LIMITED, 429, "rate-limited"],
    [ErrorCode.AUTH_ACCOUNT_FROZEN, 403, "frozen"],
    [ErrorCode.MAINTENANCE, 503, "maintenance"],
    [ErrorCode.VERSION_INCOMPATIBLE, 426, "version"],
  ] as const)("错误体 %i 对应明确状态 %s", async (code, status, kind) => {
    const { client } = setup(() => json(errorBody(code), status));
    const res = await client.login("a", "b");
    expect(res.ok).toBe(false);
    if (!res.ok) {
      expect(res.error.code).toBe(code);
      expect(res.error.kind).toBe(kind);
      expect(res.error.transport).toBe(false);
    }
  });

  it("字段级错误带出字段路径", async () => {
    const { client } = setup(() => json(errorBody(ErrorCode.ACCOUNT_NAME_LENGTH, ["account_name"]), 400));
    const res = await client.register("a", "b", 1);
    expect(!res.ok && res.error.fieldPaths).toEqual(["account_name"]);
  });

  it("断网：状态为不可用且标记 transport，错误对象不含密码", async () => {
    const { client } = setup(() => Promise.reject(new TypeError("Failed to fetch pw-secret")));
    const res = await client.login("alice", "pw-secret");
    expect(res.ok).toBe(false);
    if (!res.ok) {
      expect(res.error.transport).toBe(true);
      expect(res.error.kind).toBe("unavailable");
      expect(JSON.stringify(res.error)).not.toContain("pw-secret");
    }
  });

  it("响应体不是 JSON：按 HTTP 状态归类（503 不可用，其他内部错误）", async () => {
    const a = setup(() => new Response("<html>", { status: 503 }));
    const b = setup(() => new Response("oops", { status: 500 }));
    const ra = await a.client.login("a", "b");
    const rb = await b.client.login("a", "b");
    expect(!ra.ok && ra.error.code).toBe(ErrorCode.UNAVAILABLE);
    expect(!rb.ok && rb.error.code).toBe(ErrorCode.INTERNAL);
  });

  it("成功状态但响应体不可解析，视为 transport 失败", async () => {
    const { client } = setup(() => new Response("not json", { status: 200 }));
    const res = await client.login("a", "b");
    expect(!res.ok && res.error.transport).toBe(true);
  });
});

describe("账号接口客户端：角色删除与恢复（P2-B16）", () => {
  const life = { characterId: "7", state: "CHARACTER_LIFECYCLE_STATE_PENDING_DELETE", purgeAtUnixMs: "1800000000000" };

  it("生命周期列表：带会话令牌，解析回收期到期时刻", async () => {
    const { client, calls } = setup(() => json({ lifecycles: [life] }), "tok");
    const res = await client.listCharacterLifecycles();
    expect(calls[0]?.url).toBe("http://srv/shj.v1.AccountService/ListCharacterLifecycles");
    expect(calls[0]?.headers["Authorization"]).toBe("Bearer tok");
    expect(res.ok && res.value.lifecycles[0]?.purgeAtUnixMs).toBe(1_800_000_000_000n);
  });

  it("删除视图：按角色 ID 取，解析阻止原因与次数", async () => {
    const { client, calls } = setup(
      () => json({ view: { characterId: "7", name: "甲", recycleDays: 7, blocks: ["DELETE_BLOCK_REASON_QUOTA"], quota: { used: 3, limit: 3, windowDays: 30 } } }),
      "tok",
    );
    const res = await client.getDeleteView("7");
    expect(calls[0]?.url).toBe("http://srv/shj.v1.AccountService/GetCharacterDeleteView");
    expect(calls[0]?.body).toEqual({ characterId: "7" });
    expect(res.ok && res.value.view?.blocks).toEqual([5]);
  });

  it("再次验证身份：口令只在请求体里，用途为删除角色，带设备与 request_id", async () => {
    const { client, calls } = setup(() => json({ reverifyToken: "rv", expiresAtUnixMs: "5" }), "tok");
    const res = await client.reverifyIdentity(PW, "7");
    expect(calls[0]?.url).toBe("http://srv/shj.v1.AccountService/ReverifyIdentity");
    expect(calls[0]?.body).toEqual({
      requestId: "r-1",
      password: PW,
      purpose: "REVERIFY_PURPOSE_DELETE_CHARACTER",
      characterId: "7",
      deviceId: "dev-1",
    });
    expect(res.ok && res.value.reverifyToken).toBe("rv");
  });

  it("删除：带角色名与令牌，沿用传入的 request_id", async () => {
    const { client, calls } = setup(() => json({ lifecycle: life }), "tok");
    const res = await client.deleteCharacter({ characterId: "7", confirmName: "甲", reverifyToken: "rv" }, "req-x");
    expect(calls[0]?.url).toBe("http://srv/shj.v1.AccountService/DeleteCharacter");
    expect(calls[0]?.body).toEqual({ requestId: "req-x", characterId: "7", confirmName: "甲", reverifyToken: "rv" });
    expect(res.ok && res.value.lifecycle?.characterId).toBe("7");
  });

  it("恢复：返回生命周期与角色；错误码原样带回", async () => {
    const { client, calls } = setup(() => json({ lifecycle: { characterId: "7", state: "CHARACTER_LIFECYCLE_STATE_ACTIVE" }, character: { characterId: "7", name: "甲" } }), "tok");
    const ok = await client.restoreCharacter("7", "req-y");
    expect(calls[0]?.url).toBe("http://srv/shj.v1.AccountService/RestoreCharacter");
    expect(calls[0]?.body).toEqual({ requestId: "req-y", characterId: "7" });
    expect(ok.ok && ok.value.character?.name).toBe("甲");
    const bad = setup(() => json(errorBody(ErrorCode.CHARACTER_RESTORE_NO_SLOT), 400), "tok");
    const res = await bad.client.restoreCharacter("7");
    expect(!res.ok && res.error.code).toBe(ErrorCode.CHARACTER_RESTORE_NO_SLOT);
  });
});
