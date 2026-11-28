// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { TEXT } from "../i18n/zh";
import { App } from "./App";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

describe("奖励总账页标注", () => {
  it("账本页标出“任务子账为暂用数据”，别的页没有", async () => {
    vi.stubGlobal("fetch", async () => new Response(JSON.stringify({ code: "ERROR_CODE_NOT_IMPLEMENTED", detail: "x" }), { status: 501 }));
    window.location.hash = "#/ledger";
    render(<App />);
    expect(TEXT.ledgerQuestTemporary).toBe("任务子账为暂用数据");
    expect(screen.getByTestId("page-note").textContent).toBe(TEXT.ledgerQuestTemporary);
    cleanup();
    window.location.hash = "#/damage";
    render(<App />);
    expect(screen.queryByTestId("page-note")).toBeNull();
  });
});
