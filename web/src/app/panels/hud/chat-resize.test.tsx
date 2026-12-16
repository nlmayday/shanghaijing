// @vitest-environment jsdom
// 聊天框调尺寸的界面（窗口规格 9）：右上角、上边、右边三个拖动把手；拖动按 chat-size 的范围改尺寸，松手存本地。
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import { ChatBox } from "./ChatBox";

afterEach(cleanup);

// jsdom 没有 PointerEvent，fireEvent 退回普通 Event 会丢掉坐标；用带 pointerId 的 MouseEvent 补上。
beforeAll(() => {
  if (typeof window.PointerEvent === "function") return;
  class TestPointerEvent extends MouseEvent {
    readonly pointerId: number;
    constructor(type: string, init: PointerEventInit = {}) {
      super(type, init);
      this.pointerId = init.pointerId ?? 0;
    }
  }
  Object.defineProperty(window, "PointerEvent", { value: TestPointerEvent, configurable: true });
});

describe("聊天框拖动把手", () => {
  it("有右上角、上边、右边三个把手；拖上边往上 40 像素高度加 40，松手时报一次最终尺寸", () => {
    const onSize = vi.fn();
    const onCommit = vi.fn();
    render(<ChatBox phase="ready" messages={[]} size={{ w: 360, h: 160 }} viewport={{ width: 1920, height: 1080 }} onResize={onSize} onResizeEnd={onCommit} />);
    for (const edge of ["corner", "top", "right"]) expect(screen.getByTestId(`hud-chat-resize-${edge}`)).toBeTruthy();
    const top = screen.getByTestId("hud-chat-resize-top");
    fireEvent.pointerDown(top, { clientX: 100, clientY: 900, pointerId: 1, button: 0 });
    fireEvent.pointerMove(top, { clientX: 130, clientY: 860, pointerId: 1 });
    expect(onSize).toHaveBeenLastCalledWith({ w: 360, h: 200 });
    fireEvent.pointerUp(top, { clientX: 130, clientY: 860, pointerId: 1 });
    expect(onCommit).toHaveBeenCalledTimes(1);
    expect(onCommit).toHaveBeenLastCalledWith({ w: 360, h: 200 });
  });

  it("拖右上角宽高一起改；不按下时移动不改尺寸", () => {
    const onSize = vi.fn();
    render(<ChatBox phase="ready" messages={[]} size={{ w: 360, h: 160 }} viewport={{ width: 1920, height: 1080 }} onResize={onSize} />);
    const corner = screen.getByTestId("hud-chat-resize-corner");
    fireEvent.pointerMove(corner, { clientX: 500, clientY: 500, pointerId: 1 });
    expect(onSize).not.toHaveBeenCalled();
    fireEvent.pointerDown(corner, { clientX: 370, clientY: 880, pointerId: 1, button: 0 });
    fireEvent.pointerMove(corner, { clientX: 420, clientY: 830, pointerId: 1 });
    expect(onSize).toHaveBeenLastCalledWith({ w: 410, h: 210 });
  });

  it("折叠时不出把手", () => {
    render(<ChatBox phase="ready" messages={[]} size={{ w: 360, h: 160 }} viewport={{ width: 1920, height: 1080 }} onResize={vi.fn()} initialCollapsed />);
    expect(screen.queryByTestId("hud-chat-resize-top")).toBeNull();
  });
});
