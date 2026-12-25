import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";
import { markerOffset, unitPxOf, edgePointer, EDGE_MARGIN_U, projectMarker, TUTORIAL_LAYER_UNIT_PX } from "./tutorial-marker";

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

// 实测 2026-12-25：第 2 步的狐灵点在屏幕外，光圈画到了屏幕外，玩家看不到该往哪走。屏幕外时在边缘画一个指向它的箭头。
describe("屏幕外的教学标记：边缘指示", () => {
  const half = { x: 960, y: 540 };

  it("在屏幕内（含边距）不需要指示", () => {
    expect(edgePointer({ x: 100, y: -200 }, half, 60)).toBeNull();
  });

  it("在屏幕外：沿中心到目标的方向停在边距内，角度指向目标（0 度朝右，顺时针）", () => {
    expect(edgePointer({ x: 3000, y: 0 }, half, 60)).toEqual({ x: 900, y: 0, angleDeg: 0 });
    expect(edgePointer({ x: 0, y: 2000 }, half, 60)).toEqual({ x: 0, y: 480, angleDeg: 90 });
    const p = edgePointer({ x: -2000, y: 2000 }, half, 60)!;
    expect(p.angleDeg).toBe(135);
    expect(p.y).toBe(480);
    expect(p.x).toBe(-480);
  });
});

describe("投影加边缘指示", () => {
  it("屏幕内没有 edge；屏幕外带 edge（按 --u 换算的半屏尺寸与边距）", () => {
    const vp = { width: 1920, height: 1080 };
    expect(projectMarker({ x: 1000, y: 500 }, vp, 1).edge).toBeNull();
    expect(projectMarker({ x: 5000, y: 540 }, vp, 1).edge).toEqual({ x: 960 - EDGE_MARGIN_U, y: 0, angleDeg: 0 });
  });
});

// 2026-12-26 走查：引导层是 data-viewport="hud-pc"（--u 固定 1px），世界页却按根元素的 --u（1920 宽时 1.333px）换算，
// 偏移整体缩小，屏幕外的箭头停在屏幕中间偏下，不在边缘。换算必须用引导层自己的单位。
describe("引导层单位", () => {
  it("与 tokens.css 里 hud-pc 的 --u 一致", () => {
    const css = readFileSync(new URL("../styles/tokens.css", import.meta.url), "utf8");
    const m = /\[data-viewport="hud-pc"\]\s*\{\s*--u:\s*([\d.]+)px;/u.exec(css);
    expect(Number(m?.[1])).toBe(TUTORIAL_LAYER_UNIT_PX);
  });

  it("1920×1080 下正南很远的标记：箭头停在离底边 EDGE_MARGIN_U 的位置", () => {
    const p = projectMarker({ x: 960, y: 5000 }, { width: 1920, height: 1080 }, TUTORIAL_LAYER_UNIT_PX);
    expect(p.edge).toMatchObject({ x: 0, y: 540 - EDGE_MARGIN_U, angleDeg: 90 });
  });
});
