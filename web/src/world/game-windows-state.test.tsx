// @vitest-environment jsdom
import { act, renderHook } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { useGameWindows } from "./GameWindows";

// 系统菜单（总指挥 2026-12-02）：Esc 先关最近打开的窗口；没有窗口可关时才开系统菜单。
describe("游戏内窗口的开关", () => {
  it("closeTop 关掉最近打开的那个并报告关了；没有窗口时报告没关", () => {
    const { result } = renderHook(() => useGameWindows(true));
    expect(result.current.closeTop()).toBe(false);
    act(() => result.current.show("map"));
    act(() => result.current.show("settings"));
    let closed = false;
    act(() => {
      closed = result.current.closeTop();
    });
    expect(closed).toBe(true);
    expect([...result.current.open]).toEqual(["map"]);
  });
});
