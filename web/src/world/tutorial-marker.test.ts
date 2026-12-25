import { describe, expect, it } from "vitest";
import { markerOffset, unitPxOf } from "./tutorial-marker";

// 教学世界标记（P2-B15）：引导层按“相对屏幕中心、以 --u 为单位”的偏移画光圈，世界层给的是窗口像素，这里换算。
describe("世界标记的屏幕偏移", () => {
  it("窗口像素 → 相对窗口中心的偏移，除以 --u 的像素值", () => {
    expect(markerOffset({ x: 1260, y: 340 }, { width: 1920, height: 1080 }, 1.5)).toEqual({ x: 200, y: -133.33333333333334 });
  });

  it("--u 读不到或不是正数时按 1px", () => {
    expect(unitPxOf("1.333px")).toBe(1.333);
    expect(unitPxOf("")).toBe(1);
    expect(unitPxOf("abc")).toBe(1);
    expect(unitPxOf("0px")).toBe(1);
  });
});
