// @vitest-environment jsdom
// 复制到剪贴板：开发机 ops-web 是内网 http（非安全上下文），没有 navigator.clipboard，退回 execCommand("copy")。
import { afterEach, describe, expect, it, vi } from "vitest";
import { copyToClipboard } from "./clipboard";

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("copyToClipboard", () => {
  it("有 navigator.clipboard 时用它", async () => {
    const writeText = vi.fn(async () => undefined);
    vi.stubGlobal("navigator", { clipboard: { writeText } });
    expect(await copyToClipboard("abc")).toBe(true);
    expect(writeText).toHaveBeenCalledWith("abc");
  });

  it("没有 navigator.clipboard（非安全上下文）时用隐藏文本框加 execCommand，用完移除", async () => {
    vi.stubGlobal("navigator", {});
    let selected = "";
    const exec = vi.fn(() => {
      selected = (document.activeElement as HTMLTextAreaElement | null)?.value ?? "";
      return true;
    });
    Object.defineProperty(document, "execCommand", { value: exec, configurable: true });
    expect(await copyToClipboard("xyz")).toBe(true);
    expect(exec).toHaveBeenCalledWith("copy");
    expect(selected).toBe("xyz");
    expect(document.querySelector("textarea")).toBeNull();
  });

  it("两条路都失败时返回 false，不抛错", async () => {
    vi.stubGlobal("navigator", { clipboard: { writeText: async () => Promise.reject(new Error("denied")) } });
    Object.defineProperty(document, "execCommand", { value: () => false, configurable: true });
    expect(await copyToClipboard("q")).toBe(false);
  });
});
