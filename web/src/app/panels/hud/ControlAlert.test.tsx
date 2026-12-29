// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { lookupCopy } from "../../../i18n";
import { th } from "../../../i18n/hud";
import { ControlAlert } from "./ControlAlert";
import { StatusIcons } from "./StatusIcons";

afterEach(cleanup);

const icon = (id: string, label: string) => <i data-icon={id}>{label}</i>;

describe("失控提示（P2-A02 接线，UI-HUD-003/005）：中央偏下，状态图标＋名字＋做不了什么＋倒计时", () => {
  it("眩晕：写状态名、“无法行动”和剩余秒数（一位小数，向上取）", () => {
    render(<ControlAlert control={{ statusId: "stun", kind: "hard", remainingMs: 1240 }} icon={icon} />);
    const el = screen.getByTestId("hud-control");
    expect(el.getAttribute("data-kind")).toBe("hard");
    expect(el.textContent).toContain(lookupCopy("loc.status.stun.name"));
    expect(el.textContent).toContain(th("loc.ui.hud.control.hard"));
    expect(el.textContent).toContain(th("loc.ui.hud.danger.seconds", { s: "1.3" }));
    expect(el.querySelector("[data-icon]")).not.toBeNull();
  });

  it("沉默、缴械、定身、击退各写自己做不了的事", () => {
    for (const kind of ["silence", "disarm", "root", "knockback"] as const) {
      const r = render(<ControlAlert control={{ statusId: kind, kind, remainingMs: 500 }} icon={icon} />);
      expect(screen.getByTestId("hud-control").textContent).toContain(th(`loc.ui.hud.control.${kind}`));
      r.unmount();
    }
  });

  it("不知道剩余时间时只写名字和效果，不写秒数", () => {
    render(<ControlAlert control={{ statusId: "stun", kind: "hard", remainingMs: null }} icon={icon} />);
    expect(screen.getByTestId("hud-control").querySelector(".hud-control__time")).toBeNull();
  });

  it("控制状态都有中文名（不显示状态 ID）", () => {
    for (const id of ["stun", "knockup", "fear", "daze", "root", "knockback", "silence", "disarm", "slow"]) {
      expect(lookupCopy(`loc.status.${id}.name`), id).not.toBe(`loc.status.${id}.name`);
    }
  });

  it("状态图标行里的控制状态带标记（危险色描边），增益不带", () => {
    const { container } = render(<StatusIcons statuses={[{ statusId: "stun", stacks: 1 }, { statusId: "shield", stacks: 1 }]} icon={icon} />);
    const marks = [...container.querySelectorAll(".hud-status")].map((li) => li.getAttribute("data-control"));
    expect(marks).toEqual(["true", null]);
  });

  // 状态行改为按效果类别画线性字形（总指挥 2026-12-29，status-glyphs），末字只留在失控提示上。
  it("图标还没到时失控提示的占位格上叠状态名的末字（沉默→默）；状态行画类别字形，不再叠末字", () => {
    const r = render(<ControlAlert control={{ statusId: "silence", kind: "silence", remainingMs: 500 }} icon={icon} />);
    expect(screen.getByTestId("hud-control").querySelector(".hud-glyph")?.textContent).toBe("默");
    r.unmount();
    const { container } = render(<StatusIcons statuses={["disarm", "knockup", "fear"].map((statusId) => ({ statusId, stacks: 1, harmful: true }))} icon={(id, label, fallback) => <i data-icon={id}>{fallback ?? label}</i>} />);
    expect(container.querySelectorAll(".hud-status .hud-glyph")).toHaveLength(0);
    expect([...container.querySelectorAll(".hud-status svg")].map((g) => g.getAttribute("data-glyph"))).toEqual(["debuff", "debuff", "debuff"]);
  });
});

