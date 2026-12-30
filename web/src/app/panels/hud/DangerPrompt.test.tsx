// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { th } from "../../../i18n/hud";
import { DangerPrompt } from "./DangerPrompt";

afterEach(cleanup);

describe("关键提示（UI-HUD-005）：屏幕中央，图标＋文字＋倒计时，不只靠颜色", () => {
  it("站在预警里：写“躲开”和剩余秒数（一位小数，向上取）", () => {
    render(<DangerPrompt danger={{ kind: "area", remainingMs: 1240 }} />);
    const el = screen.getByTestId("hud-danger");
    expect(el.getAttribute("data-kind")).toBe("area");
    expect(el.textContent).toContain(th("loc.ui.hud.danger.area"));
    expect(el.textContent).toContain(th("loc.ui.hud.danger.seconds", { s: "1.3" }));
    expect(el.querySelector("svg")).not.toBeNull();
  });
  it("被锁定：写被锁定的文案", () => {
    render(<DangerPrompt danger={{ kind: "targeted", remainingMs: 300 }} />);
    expect(screen.getByTestId("hud-danger").textContent).toContain(th("loc.ui.hud.danger.targeted"));
  });
  it("给读屏器：role=alert", () => {
    render(<DangerPrompt danger={{ kind: "area", remainingMs: 300 }} />);
    expect(screen.getByRole("alert")).toBeTruthy();
  });
  it("刚走出范围停留时标 data-leaving（样式淡出）；在范围里不标", () => {
    render(<DangerPrompt danger={{ kind: "area", remainingMs: 600, leaving: true }} />);
    expect(screen.getByTestId("hud-danger").getAttribute("data-leaving")).toBe("true");
    cleanup();
    render(<DangerPrompt danger={{ kind: "area", remainingMs: 600 }} />);
    expect(screen.getByTestId("hud-danger").hasAttribute("data-leaving")).toBe(false);
  });
});
