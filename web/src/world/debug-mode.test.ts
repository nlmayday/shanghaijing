import { describe, expect, it } from "vitest";
import { debugRequested, isDebugHotkey } from "./debug-mode";

describe("调试面板开关", () => {
  it("默认隐藏", () => {
    expect(debugRequested("#/world", "")).toBe(false);
    expect(debugRequested("#/world?units=10", "")).toBe(false);
  });

  it("URL 的 hash 查询或普通查询带 debug=1 时打开", () => {
    expect(debugRequested("#/world?debug=1", "")).toBe(true);
    expect(debugRequested("#/world?units=10&debug=1", "")).toBe(true);
    expect(debugRequested("#/world", "?debug=1")).toBe(true);
  });

  it("只认 debug=1，其他取值不打开", () => {
    expect(debugRequested("#/world?debug=0", "")).toBe(false);
    expect(debugRequested("#/world?debug=true", "")).toBe(false);
    expect(debugRequested("#/world?debugger=1", "")).toBe(false);
  });

  it("快捷键 Ctrl+反引号切换，其他组合不算", () => {
    expect(isDebugHotkey({ code: "Backquote", ctrlKey: true, shiftKey: false, altKey: false, metaKey: false })).toBe(true);
    expect(isDebugHotkey({ code: "Backquote", ctrlKey: false, shiftKey: false, altKey: false, metaKey: false })).toBe(false);
    expect(isDebugHotkey({ code: "KeyD", ctrlKey: true, shiftKey: false, altKey: false, metaKey: false })).toBe(false);
    expect(isDebugHotkey({ code: "Backquote", ctrlKey: true, shiftKey: true, altKey: false, metaKey: false })).toBe(false);
  });
});
