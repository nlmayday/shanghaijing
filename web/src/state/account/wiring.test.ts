import { create, toJson } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { LoginOutcome, LoginResponseSchema } from "../../gen/shj/v1/account_pb";
import { createAccountStoreWiring } from "./wiring";

const PW = "pw-const";
const loginReply = (): Response =>
  new Response(
    JSON.stringify(
      toJson(
        LoginResponseSchema,
        create(LoginResponseSchema, {
          outcome: LoginOutcome.READY,
          accountId: "a1",
          sessionToken: "tok",
          sessionExpiresAtUnixMs: 9_000_000n,
        }),
      ),
    ),
    { status: 200 },
  );

function recorder() {
  const calls: { url: string; body: Record<string, unknown>; headers: Record<string, string> }[] = [];
  const fetchFn = (async (input: RequestInfo | URL, init?: RequestInit) => {
    calls.push({
      url: String(input),
      body: JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>,
      headers: (init?.headers ?? {}) as Record<string, string>,
    });
    return loginReply();
  }) as typeof fetch;
  return { calls, fetchFn };
}

describe("账号状态层默认接线", () => {
  it("请求发往 baseUrl，带注入的设备 ID 与客户端构建号", async () => {
    const { calls, fetchFn } = recorder();
    const store = createAccountStoreWiring({
      baseUrl: "http://api.test",
      clientBuild: "build-9",
      fetch: fetchFn,
      deviceId: () => "dev-1",
      sessionStorage: null,
      now: () => 1000,
    });
    expect(await store.login("alice", PW)).toBe(true);
    expect(calls[0]?.url).toBe("http://api.test/shj.v1.AccountService/Login");
    expect(calls[0]?.body["deviceId"]).toBe("dev-1");
    expect(calls[0]?.body["clientBuild"]).toBe("build-9");
    expect(store.get().session.status).toBe("authenticated");
  });

  it("登录后的请求带会话令牌，会话令牌写入传入的 sessionStorage", async () => {
    const { calls, fetchFn } = recorder();
    const data = new Map<string, string>();
    const store = createAccountStoreWiring({
      baseUrl: "",
      clientBuild: "b",
      fetch: fetchFn,
      deviceId: () => "d",
      sessionStorage: {
        getItem: (k) => data.get(k) ?? null,
        setItem: (k, v) => void data.set(k, v),
        removeItem: (k) => void data.delete(k),
      },
      now: () => 1000,
    });
    await store.login("alice", PW);
    expect(data.size).toBe(1);
    await store.refreshCharacters();
    expect(calls[1]?.headers["Authorization"]).toBe("Bearer tok");
  });
});
