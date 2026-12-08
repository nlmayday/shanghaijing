// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { th } from "../../../i18n/hud";
import { RecallBar } from "./RecallBar";
import type { HudRecall } from "./hud-types";

afterEach(cleanup);

const NOW = 1_000_000;
const bar = (): HTMLElement => screen.getByTestId("hud-recall");
const show = (recall: HudRecall, now = NOW): void => {
  render(<RecallBar recall={recall} now={() => now} />);
};

describe("回城读条（UI-HUD-007 回城部分）", () => {
  it("读条中：进度按服务端给的开始与结束时刻，显示剩余秒数", () => {
    show({ state: "channeling", startedAtMs: NOW - 4000, endsAtMs: NOW + 6000 });
    const progress = screen.getByRole("progressbar");
    expect(progress.getAttribute("aria-valuenow")).toBe("40");
    expect(bar().textContent).toContain(th("loc.ui.hud.recall.channeling", { seconds: "6.0" }));
  });

  it("读条时长不写死：同样的进度比例取决于服务端时间戳", () => {
    show({ state: "channeling", startedAtMs: NOW - 1000, endsAtMs: NOW + 3000 });
    expect(screen.getByRole("progressbar").getAttribute("aria-valuenow")).toBe("25");
  });

  it("被打断：显示中断原因与冷却剩余（按绝对到期时间）", () => {
    show({ state: "interrupted", reason: "damage", cooldownEndsAtMs: NOW + 28_200, resumed: false });
    expect(bar().dataset["state"]).toBe("interrupted");
    expect(bar().textContent).toContain(th("loc.ui.hud.recall.reason.damage"));
    expect(bar().textContent).toContain(th("loc.ui.hud.recall.cooldown", { seconds: 29 }));
  });

  it("自己取消（ISS-274②，不进冷却）：Esc 或再按回城键写“回城已取消”，走动写“回城已取消：移动了”，不带冷却", () => {
    show({ state: "interrupted", reason: "cancel", cooldownEndsAtMs: 0, resumed: false });
    expect(bar().textContent).toBe(th("loc.ui.hud.recall.cancelled"));
    cleanup();
    show({ state: "interrupted", reason: "move", cooldownEndsAtMs: 0, resumed: false });
    expect(bar().textContent).toBe(th("loc.ui.hud.recall.cancelled_by", { reason: th("loc.ui.hud.recall.reason.move") }));
    expect(bar().textContent).toBe("回城已取消：移动了");
    cleanup();
    // 施法也算自己取消（ISS-274②，2026-12-09 后端口径）。
    show({ state: "interrupted", reason: "cast", cooldownEndsAtMs: 0, resumed: false });
    expect(bar().textContent).toBe("回城已取消：施放了技能");
  });

  it("归营符读条（via talisman）：读条、取消、打断写“归营”", () => {
    show({ state: "channeling", startedAtMs: NOW - 4000, endsAtMs: NOW + 6000, via: "talisman" });
    expect(bar().textContent).toContain(th("loc.ui.hud.recall.talisman.channeling", { seconds: "6.0" }));
    cleanup();
    show({ state: "interrupted", reason: "cancel", cooldownEndsAtMs: 0, resumed: false, via: "talisman" });
    expect(bar().textContent).toBe("归营已取消");
    cleanup();
    show({ state: "interrupted", reason: "damage", cooldownEndsAtMs: 0, resumed: false, via: "talisman" });
    expect(bar().textContent).toBe("归营被打断：受到攻击");
  });

  it("冷却中：只显示冷却剩余；冷却到期后不再显示", () => {
    show({ state: "cooldown", cooldownEndsAtMs: NOW + 5000 });
    expect(bar().textContent).toContain(th("loc.ui.hud.recall.cooldown", { seconds: 5 }));
    cleanup();
    show({ state: "cooldown", cooldownEndsAtMs: NOW - 1 });
    expect(screen.queryByTestId("hud-recall")).toBeNull();
  });

  it("重连中结果未定：显示正在确认，不显示进度", () => {
    show({ state: "querying" });
    expect(bar().textContent).toContain(th("loc.ui.hud.recall.querying"));
    expect(screen.queryByRole("progressbar")).toBeNull();
  });

  it("重连后显示服务端给的确定结果（已回城 / 被打断）", () => {
    show({ state: "arrived", resumed: true });
    expect(bar().textContent).toContain(th("loc.ui.hud.recall.arrived_resumed"));
    cleanup();
    show({ state: "interrupted", reason: "move", cooldownEndsAtMs: NOW + 10_000, resumed: true });
    expect(bar().textContent).toContain(th("loc.ui.hud.recall.resumed"));
    expect(bar().textContent).toContain(th("loc.ui.hud.recall.reason.move"));
  });
});
