// @vitest-environment jsdom
// 本机试验场的免登录进入（P1-D15 配套，总指挥 2026-12-29）：POST /range/v1/enter 换进世界票据，之后与选角进入走同一条流程；
// 重连时再要一张。失败（make range 没起、服务端 503）给出提示，不切页面。
import { describe, expect, it, vi } from "vitest";
import { enterRange, rangeTicketStore, requestRangeTicket } from "./range-entry";

const okReply = (ticket: string) =>
  new Response(JSON.stringify({ ticket, gateway_path: "/ws", character_id: "42" }), { status: 200, headers: { "Content-Type": "application/json" } });

describe("requestRangeTicket", () => {
  it("POST 到 <接口地址>/range/v1/enter，取回票据、网关路径与角色 ID", async () => {
    const fetchFn = vi.fn(async () => okReply("t-1"));
    const r = await requestRangeTicket("http://127.0.0.1:18030", fetchFn);
    expect(fetchFn).toHaveBeenCalledWith("http://127.0.0.1:18030/range/v1/enter", expect.objectContaining({ method: "POST" }));
    expect(r).toEqual({ ticket: "t-1", gatewayPath: "/ws", characterId: "42" });
  });

  it("503、字段缺失或网络失败：返回 null", async () => {
    expect(await requestRangeTicket("", async () => new Response(JSON.stringify({ error: "x" }), { status: 503 }))).toBeNull();
    expect(await requestRangeTicket("", async () => new Response(JSON.stringify({ ticket: 1 }), { status: 200 }))).toBeNull();
    expect(await requestRangeTicket("", async () => Promise.reject(new Error("down")))).toBeNull();
  });
});

describe("rangeTicketStore", () => {
  it("第一张票据取走一次就清空；重连时 selectCharacter 再要一张", async () => {
    const fetchFn = vi.fn(async () => okReply("t-2"));
    const store = rangeTicketStore("", { ticket: "t-1", gatewayPath: "/ws", characterId: "42" }, fetchFn);
    expect(store.takeTicket()?.ticket).toBe("t-1");
    expect(store.takeTicket()).toBeNull();
    expect(await store.selectCharacter("42")).toBe(true);
    expect(store.takeTicket()?.ticket).toBe("t-2");
  });

  it("重连时要票失败：selectCharacter 返回 false", async () => {
    const store = rangeTicketStore("", { ticket: "t-1", gatewayPath: "/ws", characterId: "42" }, async () => new Response("{}", { status: 503 }));
    expect(await store.selectCharacter("42")).toBe(false);
  });
});

describe("enterRange", () => {
  it("要到票据后按选角进入同一流程进世界，成功切到世界页", async () => {
    const enterFromRoster = vi.fn(async () => ({ ok: true as const }));
    window.location.hash = "#/";
    const r = await enterRange({ baseUrl: "", clientBuild: "b", now: () => 0, fetch: async () => okReply("t-1"), load: async () => ({ enterFromRoster }) });
    expect(r).toEqual({ ok: true });
    expect(enterFromRoster).toHaveBeenCalledWith(expect.objectContaining({ characterId: "42", baseUrl: "", clientBuild: "b" }));
    expect(window.location.hash).toBe("#/world");
  });

  it("要票失败：返回试验场未启动的提示，不加载世界侧", async () => {
    const load = vi.fn();
    const r = await enterRange({ baseUrl: "", clientBuild: "b", now: () => 0, fetch: async () => new Response("{}", { status: 503 }), load });
    expect(r).toEqual({ ok: false, copyKey: "loc.ui.range.unavailable" });
    expect(load).not.toHaveBeenCalled();
  });
});
