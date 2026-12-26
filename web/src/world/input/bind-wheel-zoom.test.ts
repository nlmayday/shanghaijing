// @vitest-environment jsdom
// 滚轮拉近的输入（总指挥 2026-12-27）：只认直接落在画布上的滚轮；鼠标在界面窗口上时滚轮给窗口滚动，不缩放镜头。
import { afterEach, describe, expect, it, vi } from "vitest";
import { bindWheelZoom } from "./bind-wheel-zoom";

afterEach(() => {
  document.body.innerHTML = "";
});

const wheel = (deltaY: number): WheelEvent => new WheelEvent("wheel", { deltaY, bubbles: true, cancelable: true });

describe("滚轮拉近的输入", () => {
  it("画布上滚一格：报方向并阻止页面滚动", () => {
    const canvas = document.createElement("canvas");
    document.body.append(canvas);
    const onStep = vi.fn();
    bindWheelZoom(canvas, 100, onStep);
    const up = wheel(-100);
    canvas.dispatchEvent(up);
    expect(onStep).toHaveBeenCalledWith(-1);
    expect(up.defaultPrevented).toBe(true);
  });

  it("界面窗口上的滚轮不缩放、不拦截（窗口照常滚动）", () => {
    const canvas = document.createElement("canvas");
    const win = document.createElement("section");
    document.body.append(canvas, win);
    const onStep = vi.fn();
    bindWheelZoom(canvas, 100, onStep);
    const e = wheel(-100);
    win.dispatchEvent(e);
    expect(onStep).not.toHaveBeenCalled();
    expect(e.defaultPrevented).toBe(false);
  });

  it("触控板小步累积够一格才报；解绑后不再报", () => {
    const canvas = document.createElement("canvas");
    document.body.append(canvas);
    const onStep = vi.fn();
    const off = bindWheelZoom(canvas, 100, onStep);
    canvas.dispatchEvent(wheel(40));
    canvas.dispatchEvent(wheel(40));
    expect(onStep).not.toHaveBeenCalled();
    canvas.dispatchEvent(wheel(40));
    expect(onStep).toHaveBeenCalledWith(1);
    off();
    canvas.dispatchEvent(wheel(-300));
    expect(onStep).toHaveBeenCalledTimes(1);
  });
});
