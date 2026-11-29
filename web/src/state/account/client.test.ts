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
import { ErrorCode, ErrorReplySchema } from "../../gen/shj/v1/common_pb";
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
    const res = await client.register("alice", "pw-secret");
    expect(res.ok && res.value.accountId).toBe("a1");
    expect(calls[0]?.url).toBe("http://srv/shj.v1.AccountService/Register");
    expect(calls[0]?.body).toMatchObject({
      requestId: "r-1",
      accountName: "alice",
      password: PW,
      deviceId: "dev-1",
      clientBuild: "b-1",
    });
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
    const res = await client.register("a", "b");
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
