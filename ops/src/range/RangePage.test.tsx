// @vitest-environment jsdom
// 试验场页（P1-D16）三个按钮：保存为用例、页面重放用例、导出重放记录。接口全部用替身。
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { RANGE_TEXT } from "../i18n/range";
import type { RangeConn } from "./api";
import { RangePage } from "./RangePage";

interface Seen {
  readonly url: string;
  readonly headers: Record<string, string>;
  readonly body: Record<string, unknown>;
}

function stub(replies: Record<string, unknown>): Seen[] {
  const seen: Seen[] = [];
  vi.stubGlobal("fetch", async (url: string, init: RequestInit) => {
    seen.push({ url, headers: (init.headers ?? {}) as Record<string, string>, body: JSON.parse(String(init.body ?? "{}")) });
    const key = Object.keys(replies).find((k) => url.endsWith(k));
    if (!key) return new Response(JSON.stringify({ code: "ERROR_CODE_INVALID_ARGUMENT", detail: "unknown" }), { status: 404 });
    return new Response(JSON.stringify(replies[key]), { status: 200 });
  });
  return seen;
}

const SESSION = { character_id: "7001", map_instance_id: "range#7", gm_session: "range-local-7001" };
const LOCAL: RangeConn = { kind: "local" };
const DEV: RangeConn = { kind: "dev", key: "k".repeat(24), session: "gm-sess", operator: "planner" };

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

async function openCaseTab(): Promise<void> {
  fireEvent.click(await screen.findByRole("tab", { name: RANGE_TEXT.tabCase }));
}

describe("试验场页：用例与记录", () => {
  it("本机试验场：保存为用例调 /range/v1/save-case 并下载返回的文件", async () => {
    const seen = stub({
      "/range/v1/session": SESSION,
      "/range/v1/save-case": { fileName: "a.saved.testcase.yaml", caseYaml: "id: a.saved\n", configHash: "abc", warnings: ["w1"] },
    });
    const download = vi.fn();
    render(<RangePage conn={LOCAL} download={download} />);
    await screen.findByText("range#7");
    await openCaseTab();
    fireEvent.change(screen.getByLabelText(RANGE_TEXT.caseId), { target: { value: "a.saved" } });
    fireEvent.click(screen.getByRole("button", { name: RANGE_TEXT.saveCase }));
    await waitFor(() => expect(download).toHaveBeenCalledWith("a.saved.testcase.yaml", "id: a.saved\n"));
    const call = seen.find((s) => s.url === "/range/v1/save-case");
    expect(call?.body.caseId).toBe("a.saved");
    expect(seen.some((s) => s.url.includes("GmDebugService"))).toBe(false);
    expect(await screen.findByText("w1")).not.toBeNull();
  });

  it("开发机：保存为用例调 GM 的 SaveRangeCase，带口令、会话与本会话的试验场实例", async () => {
    const seen = stub({
      "/OpenRange": { mapInstanceId: "range#9" },
      "/SaveRangeCase": { fileName: "b.testcase.yaml", caseYaml: "id: b\n", configHash: "abc" },
    });
    const download = vi.fn();
    render(<RangePage conn={DEV} download={download} />);
    fireEvent.click(screen.getByRole("button", { name: RANGE_TEXT.connect }));
    await screen.findByText("range#9");
    await openCaseTab();
    fireEvent.change(screen.getByLabelText(RANGE_TEXT.caseId), { target: { value: "b" } });
    fireEvent.click(screen.getByRole("button", { name: RANGE_TEXT.saveCase }));
    await waitFor(() => expect(download).toHaveBeenCalledWith("b.testcase.yaml", "id: b\n"));
    const call = seen.find((s) => s.url === "/shj.v1.GmDebugService/SaveRangeCase");
    expect(call?.body).toMatchObject({ mapInstanceId: "range#9", caseId: "b" });
    expect(call?.headers["X-Shj-Gm-Session"]).toBe("gm-sess");
    expect(call?.headers["X-Shj-Gm-Key"]).toBe(DEV.kind === "dev" ? DEV.key : "");
  });

  it("页面重放用例：读入用例文件，经 RunRangeCase 执行并显示结论；失败时显示原因", async () => {
    const seen = stub({
      "/range/v1/session": SESSION,
      "/RunRangeCase": { id: "qingming.qmj_a3_dummy", verdict: "FAIL", error: "hit 1 differs", elapsedMs: 12 },
    });
    render(<RangePage conn={LOCAL} download={vi.fn()} />);
    await screen.findByText("range#7");
    await openCaseTab();
    const file = new File(["id: qingming.qmj_a3_dummy\n"], "qmj_a3_dummy.testcase.yaml", { type: "text/yaml" });
    fireEvent.change(screen.getByLabelText(RANGE_TEXT.caseFile), { target: { files: [file] } });
    const run = screen.getByRole("button", { name: RANGE_TEXT.runCase }) as HTMLButtonElement;
    await waitFor(() => expect(run.disabled).toBe(false));
    fireEvent.click(run);
    expect(await screen.findByText("hit 1 differs")).not.toBeNull();
    expect(screen.getByTestId("case-verdict").textContent).toContain("FAIL");
    const call = seen.find((s) => s.url === "/range/v1/gm/RunRangeCase");
    expect(call?.body.caseYaml).toBe("id: qingming.qmj_a3_dummy\n");
  });

  it("导出重放记录：调 ExportRangeRecord，把记录解码成 JSON 文件下载", async () => {
    const record = JSON.stringify({ version: 1, config_hash: "abc" });
    const seen = stub({
      "/range/v1/session": SESSION,
      "/ExportRangeRecord": { record: btoa(record), configHash: "abc", inputs: "3" },
    });
    const download = vi.fn();
    render(<RangePage conn={LOCAL} download={download} />);
    await screen.findByText("range#7");
    await openCaseTab();
    fireEvent.click(screen.getByRole("button", { name: RANGE_TEXT.exportRecord }));
    await waitFor(() => expect(download).toHaveBeenCalledWith(expect.stringMatching(/\.range-record\.json$/), record));
    expect(seen.find((s) => s.url === "/range/v1/gm/ExportRangeRecord")?.body.mapInstanceId).toBe("range#7");
  });

  it("开发机：重放用例只在本机试验场可用，按钮置灰并带悬停提示", async () => {
    const seen = stub({ "/OpenRange": { mapInstanceId: "range#9" } });
    render(<RangePage conn={DEV} download={vi.fn()} />);
    fireEvent.click(screen.getByRole("button", { name: RANGE_TEXT.connect }));
    await screen.findByText("range#9");
    await openCaseTab();
    const file = new File(["id: a\n"], "a.testcase.yaml", { type: "text/yaml" });
    fireEvent.change(screen.getByLabelText(RANGE_TEXT.caseFile), { target: { files: [file] } });
    const run = screen.getByRole("button", { name: RANGE_TEXT.runCase }) as HTMLButtonElement;
    await new Promise((r) => setTimeout(r, 50));
    expect(run.disabled).toBe(true);
    expect(run.title).toBe(RANGE_TEXT.localOnly);
    fireEvent.click(run);
    expect(seen.some((s) => s.url.endsWith("/RunRangeCase"))).toBe(false);
  });

  it("本机试验场：重放用例按钮可用、没有“仅本机”提示", async () => {
    stub({ "/range/v1/session": SESSION });
    render(<RangePage conn={LOCAL} download={vi.fn()} />);
    await screen.findByText("range#7");
    await openCaseTab();
    const file = new File(["id: a\n"], "a.testcase.yaml", { type: "text/yaml" });
    fireEvent.change(screen.getByLabelText(RANGE_TEXT.caseFile), { target: { files: [file] } });
    const run = screen.getByRole("button", { name: RANGE_TEXT.runCase }) as HTMLButtonElement;
    await waitFor(() => expect(run.disabled).toBe(false));
    expect(run.title).not.toBe(RANGE_TEXT.localOnly);
  });

  it("未连上试验场时按钮禁用；接口出错时显示错误码", async () => {
    stub({ "/OpenRange": { code: "ERROR_CODE_PERMISSION_DENIED" } });
    vi.stubGlobal("fetch", async () => new Response(JSON.stringify({ code: "ERROR_CODE_PERMISSION_DENIED", detail: "wrong key" }), { status: 401 }));
    render(<RangePage conn={DEV} download={vi.fn()} />);
    await openCaseTab();
    expect((screen.getByRole("button", { name: RANGE_TEXT.exportRecord }) as HTMLButtonElement).disabled).toBe(true);
    fireEvent.click(screen.getByRole("button", { name: RANGE_TEXT.connect }));
    expect(await screen.findByText("ERROR_CODE_PERMISSION_DENIED")).not.toBeNull();
  });
});

// 总指挥 2026-12-31：GM 测试页加“删除 GM 刷出的怪”（DespawnEntity，ISS-411）；403（不是 GM 刷的）、404（不在该实例或已死）原样显示。
describe("试验场页：删除 GM 刷出的怪", () => {
  async function openField(): Promise<void> {
    render(<RangePage conn={DEV} download={vi.fn()} />);
    fireEvent.click(screen.getByRole("button", { name: RANGE_TEXT.connect }));
    await screen.findByText("range#9");
    fireEvent.click(await screen.findByRole("tab", { name: RANGE_TEXT.tabField }));
  }

  it("调 DespawnEntity：实例默认本会话的试验场，可改；显示删掉的实体与模板", async () => {
    const seen = stub({ "/OpenRange": { mapInstanceId: "range#9" }, "/DespawnEntity": { entityId: "42", templateId: "m108" } });
    await openField();
    const btn = screen.getByRole("button", { name: RANGE_TEXT.despawn }) as HTMLButtonElement;
    expect(btn.disabled).toBe(true);
    fireEvent.change(screen.getByLabelText(RANGE_TEXT.despawnEntityId), { target: { value: "42" } });
    fireEvent.click(btn);
    expect(await screen.findByText(/m108/u)).not.toBeNull();
    expect(seen.find((s) => s.url.endsWith("/DespawnEntity"))?.body).toEqual({ mapInstanceId: "range#9", entityId: "42" });
    fireEvent.change(screen.getByLabelText(RANGE_TEXT.despawnInstance), { target: { value: "w01#1" } });
    fireEvent.click(btn);
    await waitFor(() => expect(seen.filter((s) => s.url.endsWith("/DespawnEntity")).at(-1)?.body).toEqual({ mapInstanceId: "w01#1", entityId: "42" }));
  });

  it("403、404 原样显示状态码与错误码", async () => {
    stub({ "/OpenRange": { mapInstanceId: "range#9" } });
    await openField();
    vi.stubGlobal("fetch", async () => new Response(JSON.stringify({ code: "ERROR_CODE_PERMISSION_DENIED", detail: "not gm spawned" }), { status: 403 }));
    fireEvent.change(screen.getByLabelText(RANGE_TEXT.despawnEntityId), { target: { value: "7" } });
    fireEvent.click(screen.getByRole("button", { name: RANGE_TEXT.despawn }));
    expect(await screen.findByText("HTTP 403")).not.toBeNull();
    expect(screen.getByText("ERROR_CODE_PERMISSION_DENIED")).not.toBeNull();
    vi.stubGlobal("fetch", async () => new Response(JSON.stringify({ code: "ERROR_CODE_WORLD_NOT_IN_MAP" }), { status: 404 }));
    fireEvent.click(screen.getByRole("button", { name: RANGE_TEXT.despawn }));
    expect(await screen.findByText("HTTP 404")).not.toBeNull();
    expect(screen.getByText("ERROR_CODE_WORLD_NOT_IN_MAP")).not.toBeNull();
  });
});
