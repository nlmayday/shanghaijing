// @vitest-environment jsdom
import { act, cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { SlotGrid } from "./WindowParts";

const box = (el: HTMLElement, scrollHeight: number, clientHeight: number, scrollTop: number): void => {
  Object.defineProperty(el, "scrollHeight", { configurable: true, value: scrollHeight });
  Object.defineProperty(el, "clientHeight", { configurable: true, value: clientHeight });
  Object.defineProperty(el, "scrollTop", { configurable: true, writable: true, value: scrollTop });
};

describe("格子区下面还有内容时的渐隐提示（总指挥 2026-12-28：窗口压低后最后一行露半格，要让人知道下面还有）", () => {
  afterEach(cleanup);

  it("没滚到底时标 data-more-below，滚到底去掉", () => {
    render(<SlotGrid cols={10} rows={7} label="格子">{null}</SlotGrid>);
    const grid = screen.getByRole("group", { name: "格子" });
    box(grid, 500, 300, 0);
    act(() => { grid.dispatchEvent(new Event("scroll")); });
    expect(grid.hasAttribute("data-more-below")).toBe(true);
    box(grid, 500, 300, 200);
    act(() => { grid.dispatchEvent(new Event("scroll")); });
    expect(grid.hasAttribute("data-more-below")).toBe(false);
  });

  it("放得下（不需要滚动）时不标", () => {
    render(<SlotGrid cols={10} rows={7} label="格子">{null}</SlotGrid>);
    const grid = screen.getByRole("group", { name: "格子" });
    box(grid, 300, 300, 0);
    act(() => { grid.dispatchEvent(new Event("scroll")); });
    expect(grid.hasAttribute("data-more-below")).toBe(false);
  });
});
