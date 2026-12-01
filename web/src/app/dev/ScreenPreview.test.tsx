// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import ScreenPreview from "./ScreenPreview";

afterEach(cleanup);

describe("整屏预览页", () => {
  it("s=hud&win=1：HUD 上叠一个可拖动的窗口式面板（P1-C19 截图验收用，P1 还没有游戏内面板）", () => {
    window.location.hash = "#/dev/screens?s=hud&win=1";
    render(<ScreenPreview />);
    const win = screen.getByRole("dialog");
    expect(win.classList.contains("ui-window--inline")).toBe(false);
    expect(screen.getByTestId("hud")).toBeTruthy();
  });

  it("不带 win 参数时没有窗口", () => {
    window.location.hash = "#/dev/screens?s=hud";
    render(<ScreenPreview />);
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});
