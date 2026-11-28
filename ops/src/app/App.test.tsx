// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { PAGE_TITLES, TEXT } from "../i18n/zh";
import { App } from "./App";
import { PAGES } from "./pages";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

function stubServer(): string[] {
  const calls: string[] = [];
  vi.stubGlobal("fetch", async (input: string, init: RequestInit) => {
    const method = input.replace("/shj.v1.CalcService/", "");
    calls.push(`${method} ${String(init.body)}`);
    const meta = { configVersion: "dev-abc", configHash: "abcdef0123456789", formulaVersion: "fv-1", seed: "7" };
    const bodies: Record<string, unknown> = {
      GetCatalog: { meta, entries: [{ kind: "scene_type", id: "PVE" }, { kind: "param", id: "param:A-V1/x" }] },
      GetConfigStatus: { meta, loadedAtUnixMs: "0", checks: [{ checkId: "CFG-CHK-001", state: "CHECK_STATE_NO_DATA" }], domains: [{ domainId: "loot" }] },
      CalcDamage: { meta, normalDamage: "106", critDamage: "159" },
    };
    const body = bodies[method];
    return body
      ? new Response(JSON.stringify(body), { status: 200 })
      : new Response(JSON.stringify({ code: "ERROR_CODE_NOT_IMPLEMENTED", detail: "等 P0-D11" }), { status: 501 });
  });
  return calls;
}

describe("工作台外壳", () => {
  it("列出全部页面，首页显示校验状态与“该域尚无数据”", async () => {
    stubServer();
    render(<App />);
    expect(PAGES).toHaveLength(19);
    for (const p of PAGES) expect(screen.getAllByText(PAGE_TITLES[p.id] ?? p.id).length).toBeGreaterThan(0);
    await waitFor(() => expect(screen.getAllByText(TEXT.noData).length).toBeGreaterThan(0));
    expect(screen.getByTestId("config-hash").textContent).toBe("abcdef012345");
  });

  it("伤害页提交后显示结果；依赖未就绪的页显示等哪条任务；覆盖打开时顶部提示", async () => {
    const calls = stubServer();
    window.location.hash = "#/damage";
    render(<App />);
    fireEvent.change(document.getElementById("f-attacker.attackMin") as HTMLInputElement, { target: { value: "100" } });
    fireEvent.click(screen.getByText(TEXT.overrideOpen));
    expect(screen.getByTestId("override-banner")).not.toBeNull();
    fireEvent.click(screen.getByText(TEXT.submit));
    await screen.findByText("159");
    expect(calls.find((c) => c.startsWith("CalcDamage "))).toContain('"attacker":{"attackMin":"100"}');
    window.location.hash = "#/review";
    window.dispatchEvent(new HashChangeEvent("hashchange"));
    await screen.findByText("等 P0-D11");
    expect(screen.getByTestId("override-banner")).not.toBeNull();
  });
});
