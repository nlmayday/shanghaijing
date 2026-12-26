// @vitest-environment jsdom
import { act, renderHook } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { WINDOW_LAYOUT_EVENT } from "../ui/Window";
import { hintCovered, useHintYield } from "./tutorial-yield";

// 总指挥 2026-12-26：功法面板盖住半截“精英预警”提示条。系统窗口与提示条有重叠就让开；不重叠（例如在右侧的背包）照常显示。
describe("提示条是否被系统窗口盖住", () => {
  const hint = { left: 680, top: 80, right: 1240, bottom: 132 };
  it("有窗口与提示条重叠：让开", () => {
    expect(hintCovered(hint, [{ left: 680, top: 100, right: 1240, bottom: 600 }])).toBe(true);
  });
  it("窗口都不重叠（只挨着边也不算）、没有窗口、量不到提示条：不让开", () => {
    expect(hintCovered(hint, [{ left: 1300, top: 100, right: 1700, bottom: 700 }, { left: 680, top: 132, right: 1240, bottom: 600 }])).toBe(false);
    expect(hintCovered(hint, [])).toBe(false);
    expect(hintCovered(null, [{ left: 0, top: 0, right: 1920, bottom: 1080 }])).toBe(false);
  });
});

// 总指挥 2026-12-26：不在空闲时一直跑定时器；窗口出现、关掉、拖动结束（窗口布局事件）、页面尺寸变化时重算。
describe("useHintYield：事件驱动", () => {
  const box = (left: number, top: number, w: number, h: number) => ({ left, top, right: left + w, bottom: top + h, width: w, height: h, x: left, y: top, toJSON: () => ({}) });
  afterEach(() => {
    document.body.innerHTML = "";
    vi.restoreAllMocks();
  });

  it("有窗口压着提示条时让开；窗口拖开（布局事件）后回来；不开定时器", async () => {
    const interval = vi.spyOn(window, "setInterval");
    const hint = document.createElement("div");
    hint.dataset["testid"] = "tutorial-hint";
    hint.getBoundingClientRect = () => box(680, 80, 560, 52);
    const win = document.createElement("section");
    win.className = "ui-window";
    let at = box(680, 100, 560, 500);
    win.getBoundingClientRect = () => at;
    document.body.append(hint, win);
    const settle = () => act(async () => new Promise<void>((done) => setTimeout(done, 0)));
    const { result } = renderHook(() => useHintYield(1));
    await settle();
    expect(result.current).toBe(true);
    at = box(1300, 100, 400, 500);
    act(() => {
      window.dispatchEvent(new Event(WINDOW_LAYOUT_EVENT));
    });
    await settle();
    expect(result.current).toBe(false);
    // 不靠定时轮询（waitFor 自己会开定时器，所以这里不用 waitFor）。
    expect(interval).not.toHaveBeenCalled();
  });
});
