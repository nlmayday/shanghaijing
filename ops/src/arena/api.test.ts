// GM 测试页（P2-D09）的接口调用：GM 钥匙由操作者粘贴、只在内存里，只发往同源 GM 路由；报错不带钥匙。
import { afterEach, describe, expect, it, vi } from "vitest";
import { arenaCall, newRequestId, newSession } from "./api";

interface Seen {
  readonly url: string;
  readonly headers: Record<string, string>;
  readonly body: unknown;
}

function stub(status: number, reply: unknown): Seen[] {
  const seen: Seen[] = [];
  vi.stubGlobal("fetch", async (url: string, init: RequestInit) => {
    seen.push({ url, headers: (init.headers ?? {}) as Record<string, string>, body: JSON.parse(String(init.body ?? "{}")) });
    return new Response(JSON.stringify(reply), { status });
  });
  return seen;
}

afterEach(() => vi.unstubAllGlobals());

describe("arenaCall", () => {
  it("同源 POST GmDebugService，带钥匙、会话与操作者", async () => {
    const seen = stub(200, { node: 3 });
    const r = await arenaCall({ key: "k".repeat(24), session: "arena-abc", operator: "planner" }, "InspectCharacter", { characterId: "7" });
    expect(r).toEqual({ ok: true, json: { node: 3 } });
    expect(seen[0]?.url).toBe("/shj.v1.GmDebugService/InspectCharacter");
    expect(seen[0]?.headers["X-Shj-Gm-Session"]).toBe("arena-abc");
    expect(seen[0]?.headers["X-Shj-Gm-Operator"]).toBe("planner");
    expect(seen[0]?.headers["X-Shj-Gm-Key"]).toBe("k".repeat(24));
    expect(seen[0]?.body).toEqual({ characterId: "7" });
  });

  it("钥匙为空时不发钥匙头（服务端回 PERMISSION_DENIED，原样显示）", async () => {
    const seen = stub(401, { code: "ERROR_CODE_PERMISSION_DENIED", detail: "missing or wrong GM key" });
    const r = await arenaCall({ key: "", session: "s", operator: "o" }, "InspectCharacter", {});
    expect(Object.keys(seen[0]?.headers ?? {}).some((h) => /key/i.test(h))).toBe(false);
    expect(r).toEqual({ ok: false, status: 401, code: "ERROR_CODE_PERMISSION_DENIED", detail: "missing or wrong GM key" });
  });

  it("报错原文里出现钥匙时遮掉", async () => {
    const key = "secret-key-0123456789";
    stub(400, { code: "ERROR_CODE_INVALID_ARGUMENT", detail: `bad header ${key}` });
    const r = await arenaCall({ key, session: "s", operator: "o" }, "InspectCharacter", {});
    expect(JSON.stringify(r)).not.toContain(key);
  });

  it("服务端拒绝：HTTP 状态、错误码与原文都带回", async () => {
    stub(403, { code: "ERROR_CODE_GM_NOT_TEST_ACCOUNT", detail: "character 9 is not on a test account" });
    const r = await arenaCall({ key: "k", session: "s", operator: "o" }, "GrantTestItems", {});
    expect(r).toEqual({ ok: false, status: 403, code: "ERROR_CODE_GM_NOT_TEST_ACCOUNT", detail: "character 9 is not on a test account" });
  });

  it("回包不是 JSON：错误码为 HTTP_状态", async () => {
    vi.stubGlobal("fetch", async () => new Response("bad gateway", { status: 502 }));
    expect(await arenaCall({ key: "k", session: "s", operator: "o" }, "SampleLoot", {})).toEqual({ ok: false, status: 502, code: "HTTP_502", detail: "" });
  });

  it("网络失败", async () => {
    vi.stubGlobal("fetch", async () => {
      throw new Error("offline");
    });
    expect(await arenaCall({ key: "k", session: "s", operator: "o" }, "SampleLoot", {})).toEqual({ ok: false, status: 0, code: "NETWORK", detail: "offline" });
  });
});

describe("newSession", () => {
  it("每次不同，只含可见 ASCII，不超过 64 字符", () => {
    const a = newSession();
    const b = newSession();
    expect(a).not.toBe(b);
    expect(a).toMatch(/^[!-~]{1,64}$/);
  });
});

describe("非安全上下文（开发机是内网 http）", () => {
  it("没有 crypto.randomUUID 时会话与请求 ID 照常生成", () => {
    vi.stubGlobal("crypto", { getRandomValues: globalThis.crypto.getRandomValues.bind(globalThis.crypto) });
    const s = newSession();
    expect(s).toMatch(/^arena-[!-~]+$/);
    expect(s.length).toBeLessThanOrEqual(64);
    expect(newRequestId("grant")).toMatch(/^grant-[!-~]+$/);
    expect(newSession()).not.toBe(s);
  });
});
