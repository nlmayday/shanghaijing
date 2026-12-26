// @vitest-environment jsdom
// P2-A18 护送提示：屏幕上方居中一条；离太远时是警示样式并给剩余秒数，结束时写原因。
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { th } from "../../../i18n/hud";
import { EscortBanner } from "./EscortBanner";

afterEach(cleanup);

const base = { reached: 1, count: 3, leftS: 0, end: null } as const;

describe("护送提示", () => {
  it("跟随中：写护送中和检查点进度", () => {
    render(<EscortBanner escort={{ ...base, phase: "following" }} />);
    const el = screen.getByTestId("hud-escort");
    expect(el.getAttribute("data-phase")).toBe("following");
    expect(el.textContent).toContain(th("loc.ui.hud.escort.following"));
    expect(el.textContent).toContain(th("loc.ui.hud.escort.progress", { reached: 1, count: 3 }));
  });

  it("离太远：警示文案带剩余秒数，给读屏器 role=alert", () => {
    render(<EscortBanner escort={{ ...base, phase: "too_far", leftS: 8 }} />);
    expect(screen.getByRole("alert").textContent).toContain(th("loc.ui.hud.escort.too_far", { seconds: 8 }));
  });

  it("等你、退回检查点各写各的", () => {
    const { rerender } = render(<EscortBanner escort={{ ...base, phase: "waiting" }} />);
    expect(screen.getByTestId("hud-escort").textContent).toContain(th("loc.ui.hud.escort.waiting"));
    rerender(<EscortBanner escort={{ ...base, phase: "recovering" }} />);
    expect(screen.getByTestId("hud-escort").textContent).toContain(th("loc.ui.hud.escort.recovering"));
  });

  it("结束：按原因写结果，四种都有文案", () => {
    for (const end of ["success", "abandoned_too_far", "escorter_died", "objective_gone"] as const) {
      const { unmount } = render(<EscortBanner escort={{ ...base, phase: "ended", end }} />);
      const el = screen.getByTestId("hud-escort");
      expect(el.getAttribute("data-end")).toBe(end);
      expect(el.textContent).toBe(th(`loc.ui.hud.escort.end.${end}`));
      expect(el.textContent).not.toMatch(/^loc\./);
      unmount();
    }
  });
});
