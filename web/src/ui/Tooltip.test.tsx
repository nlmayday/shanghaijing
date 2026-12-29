// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { Tooltip, placeBeside, placeTooltip } from "./Tooltip";
import config from "./ui-config.json";

afterEach(cleanup);

describe("提示框（Tooltip，P1-C19）", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  const show = () =>
    render(
      <Tooltip content={<span>破军斩</span>}>
        <button type="button">技能</button>
      </Tooltip>,
    );

  it("悬停超过延迟才出现，移开立即消失", () => {
    show();
    const anchor = screen.getByRole("button").parentElement as HTMLElement;
    fireEvent.pointerEnter(anchor);
    act(() => void vi.advanceTimersByTime(config.tooltipDelayMs - 1));
    expect(screen.queryByRole("tooltip")).toBeNull();
    act(() => void vi.advanceTimersByTime(1));
    expect(screen.getByRole("tooltip").textContent).toBe("破军斩");
    expect(anchor.getAttribute("aria-describedby")).toBe(screen.getByRole("tooltip").id);
    fireEvent.pointerLeave(anchor);
    expect(screen.queryByRole("tooltip")).toBeNull();
  });

  // 巡检 2026-12-29：窗口面板带 backdrop-filter，是固定定位的参照，提示框按视口算的位置画在窗口里会偏、会被切。
  it("悬停提示挂到页面顶层、用 HUD 设计单位；钉住的提示仍贴着锚点画在原处", () => {
    render(
      <div className="ui-panel">
        <Tooltip content={<span>破军斩</span>}>
          <button type="button">技能</button>
        </Tooltip>
        <Tooltip content={<span>钉住</span>} open>
          <button type="button">钉</button>
        </Tooltip>
      </div>,
    );
    const anchor = screen.getByRole("button", { name: "技能" }).parentElement as HTMLElement;
    fireEvent.pointerEnter(anchor);
    act(() => void vi.advanceTimersByTime(config.tooltipDelayMs));
    const tips = screen.getAllByRole("tooltip");
    const hover = tips.find((t) => t.textContent === "破军斩") as HTMLElement;
    const pinned = tips.find((t) => t.textContent === "钉住") as HTMLElement;
    expect(hover.parentElement).toBe(document.body);
    expect(hover.getAttribute("data-viewport")).toBe("hud-pc");
    expect(anchor.getAttribute("aria-describedby")).toBe(hover.id);
    expect(pinned.closest(".ui-panel")).not.toBeNull();
  });

  it("键盘聚焦立即出现，失焦消失", () => {
    show();
    fireEvent.focus(screen.getByRole("button"));
    expect(screen.getByRole("tooltip")).toBeTruthy();
    fireEvent.blur(screen.getByRole("button"));
    expect(screen.queryByRole("tooltip")).toBeNull();
  });

  it("suppressed 为真时悬停也不显示（同一处正显示别的提示，如技能键的禁用原因）；恢复后仍悬停就重新显示", () => {
    const view = (suppressed: boolean) => (
      <Tooltip suppressed={suppressed} content={<span>破军斩</span>}>
        <button type="button">技能</button>
      </Tooltip>
    );
    const r = render(view(false));
    fireEvent.pointerEnter(screen.getByRole("button").parentElement as HTMLElement);
    act(() => void vi.advanceTimersByTime(config.tooltipDelayMs));
    expect(screen.getByRole("tooltip")).toBeTruthy();
    r.rerender(view(true));
    expect(screen.queryByRole("tooltip")).toBeNull();
    r.rerender(view(false));
    expect(screen.getByRole("tooltip")).toBeTruthy();
  });

  it("延迟期间移开不出现", () => {
    show();
    const anchor = screen.getByRole("button").parentElement as HTMLElement;
    fireEvent.pointerEnter(anchor);
    fireEvent.pointerLeave(anchor);
    act(() => void vi.advanceTimersByTime(config.tooltipDelayMs * 2));
    expect(screen.queryByRole("tooltip")).toBeNull();
  });
});

describe("提示框定位（纯函数）", () => {
  const view = { width: 1000, height: 600 };
  const tip = { width: 200, height: 80 };

  it("默认在锚点上方居中，留出间距", () => {
    const p = placeTooltip({ left: 400, top: 300, width: 40, height: 40 }, tip, view, 8);
    expect(p).toEqual({ left: 320, top: 212, side: "top" });
  });

  it("上方放不下时翻到下方", () => {
    const p = placeTooltip({ left: 400, top: 20, width: 40, height: 40 }, tip, view, 8);
    expect(p.side).toBe("bottom");
    expect(p.top).toBe(68);
  });

  it("左右超出视口时夹回视口内", () => {
    expect(placeTooltip({ left: 0, top: 300, width: 40, height: 40 }, tip, view, 8).left).toBe(8);
    expect(placeTooltip({ left: 980, top: 300, width: 20, height: 40 }, tip, view, 8).left).toBe(792);
  });
});

describe("样张预览", () => {
  it("open 为真时直接显示（样张页用），不等悬停", () => {
    render(
      <Tooltip open content={<span>说明</span>}>
        <button type="button">x</button>
      </Tooltip>,
    );
    expect(screen.getByRole("tooltip").textContent).toBe("说明");
  });
});

describe("提示框放在容器旁边（NPC 菜单等列表：不盖住其他行）", () => {
  const view = { width: 1000, height: 600 };
  const tip = { width: 200, height: 40 };
  const menu = { left: 300, top: 100, width: 320, height: 300 };
  const row = { left: 310, top: 200, width: 300, height: 32 };

  it("默认在容器右侧，与行顶齐平", () => {
    expect(placeBeside(row, menu, tip, view, 8)).toEqual({ left: 628, top: 200, side: "right" });
  });

  it("右侧放不下时放左侧", () => {
    const right = { ...menu, left: 700 };
    expect(placeBeside({ ...row, left: 710 }, right, tip, view, 8)).toEqual({ left: 492, top: 200, side: "left" });
  });

  it("下边超出视口时上移到视口内", () => {
    expect(placeBeside({ ...row, top: 590 }, menu, tip, view, 8).top).toBe(552);
  });
});
