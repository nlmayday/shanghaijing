// @vitest-environment jsdom
// 头像下的状态图标（总指挥 2026-12-29，C14）：减益与增益边框分色（data-harmful）；有时限的画转圈遮罩与剩余秒数角标，
// 无时限的不画；悬停用 ui/ 的通用提示框（不用浏览器原生 title），写名称、效果类别与剩余时间。
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { StatusCategory } from "../../../gen/shj/v1/world_combat_pb";
import { th } from "../../../i18n/hud";
import { lookupCopy } from "../../../i18n";
import uiConfig from "../../../ui/ui-config.json";
import { StatusIcons } from "./StatusIcons";

afterEach(cleanup);

const icon = (id: string, label: string) => <i data-icon={id}>{label}</i>;

describe("状态图标", () => {
  it("不用原生 title；减益带 data-harmful，增益不带", () => {
    render(<StatusIcons icon={icon} statuses={[{ statusId: "slow", stacks: 1, harmful: true, category: StatusCategory.SLOW }, { statusId: "buff_stat", stacks: 1, category: StatusCategory.BUFF_STAT }]} />);
    const items = screen.getAllByRole("listitem");
    expect(items.map((li) => li.getAttribute("title"))).toEqual([null, null]);
    expect(items.map((li) => li.getAttribute("data-harmful"))).toEqual(["true", null]);
  });

  it("有时限：剩余秒数角标与转圈遮罩（剩余比例写进 --status-left）；无时限都不画", () => {
    render(<StatusIcons icon={icon} statuses={[{ statusId: "slow", stacks: 1, harmful: true, timer: { remainingS: 5, fraction: 0.45 } }, { statusId: "flaw", stacks: 1 }]} />);
    const [timed, forever] = screen.getAllByRole("listitem");
    expect(timed?.querySelector(".hud-status__time")?.textContent).toBe("5");
    expect((timed?.querySelector(".hud-status__sweep") as HTMLElement | null)?.style.getPropertyValue("--status-left")).toBe("0.45");
    expect(forever?.querySelector(".hud-status__time")).toBeNull();
    expect(forever?.querySelector(".hud-status__sweep")).toBeNull();
  });

  it("图标多于一行时换行，上限读 hud-config（不再只显示 4 个）", () => {
    const many = Array.from({ length: 9 }, (_, i) => ({ statusId: `s${i}`, stacks: 1 }));
    render(<StatusIcons icon={icon} statuses={many} />);
    expect(screen.getAllByRole("listitem")).toHaveLength(9);
  });

  it("悬停：通用提示框写名称、效果类别与剩余时间", () => {
    vi.useFakeTimers();
    try {
      render(<StatusIcons icon={icon} statuses={[{ statusId: "slow", stacks: 1, harmful: true, category: StatusCategory.SLOW, timer: { remainingS: 5, fraction: 0.45 } }]} />);
      fireEvent.pointerEnter(screen.getByRole("listitem").querySelector(".ui-tip-anchor") ?? screen.getByRole("listitem"));
      act(() => vi.advanceTimersByTime(uiConfig.tooltipDelayMs));
      const tip = screen.getByRole("tooltip");
      expect(tip.textContent).toContain(lookupCopy("loc.status.slow.name"));
      // 名称与类别常同字（减速／减速），类别一行带标签（实机 2026-12-29）。
      expect(tip.textContent).toContain(th("loc.ui.hud.status.category_line", { category: th("loc.ui.hud.status.category.slow") }));
      expect(tip.textContent).toContain(th("loc.ui.hud.status.remaining", { seconds: 5 }));
    } finally {
      vi.useRealTimers();
    }
  });

  it("自身框下的状态图标：提示框放在两行格右侧（不盖住头像，实机 2026-12-29）", () => {
    vi.useFakeTimers();
    try {
      render(
        <div className="hud-buffs">
          <StatusIcons icon={icon} statuses={[{ statusId: "slow", stacks: 1, harmful: true }]} />
        </div>,
      );
      fireEvent.pointerEnter(screen.getByRole("listitem").querySelector(".ui-tip-anchor") ?? screen.getByRole("listitem"));
      act(() => vi.advanceTimersByTime(uiConfig.tooltipDelayMs));
      expect(screen.getByRole("tooltip").getAttribute("data-side")).toBe("right");
    } finally {
      vi.useRealTimers();
    }
  });

  it("图标按效果类别取资源 ID，图没到时画该类别的线性字形（总指挥 2026-12-29）", () => {
    render(<StatusIcons icon={(id, label, fallback) => <i data-icon={id}>{fallback ?? label}</i>} statuses={[{ statusId: "slow", stacks: 1, harmful: true, category: StatusCategory.SLOW }, { statusId: "x", stacks: 1 }]} />);
    const icons = [...document.querySelectorAll("[data-icon]")];
    expect(icons.map((i) => i.getAttribute("data-icon"))).toEqual(["UI_STATUSSLOW_DEFAULT_ICON_V001", "UI_STATUSBUFF_DEFAULT_ICON_V001"]);
    expect(icons.map((i) => i.querySelector("svg")?.getAttribute("data-glyph"))).toEqual(["slow", "buff"]);
  });

  // 目标框（总指挥 2026-12-29）：最多两行，超出的收成“+N”，悬停展开；自己施加的边框加亮。
  it("给了上限：超出时显示上限减一个图标加“+N”，悬停“+N”在提示框里展开其余图标", () => {
    vi.useFakeTimers();
    try {
      const six = Array.from({ length: 6 }, (_, i) => ({ statusId: `s${i}`, stacks: 1 }));
      render(<StatusIcons icon={(id, label, fallback) => <i data-icon={id}>{fallback ?? label}</i>} statuses={six} max={4} />);
      const items = screen.getAllByRole("listitem");
      expect(items).toHaveLength(4);
      const more = items[3];
      expect(more?.textContent).toBe(th("loc.ui.hud.status.more", { count: 3 }));
      fireEvent.pointerEnter(more?.querySelector(".ui-tip-anchor") ?? more!);
      act(() => vi.advanceTimersByTime(uiConfig.tooltipDelayMs));
      expect(screen.getByRole("tooltip").querySelectorAll(".hud-status svg")).toHaveLength(3);
    } finally {
      vi.useRealTimers();
    }
  });

  it("不超过上限：全部显示，没有“+N”", () => {
    render(<StatusIcons icon={icon} statuses={[{ statusId: "a", stacks: 1 }, { statusId: "b", stacks: 1 }]} max={4} />);
    expect(screen.getAllByRole("listitem")).toHaveLength(2);
    expect(document.querySelector(".hud-status--more")).toBeNull();
  });

  it("自己施加的状态带 data-mine（边框加亮）", () => {
    render(<StatusIcons icon={icon} statuses={[{ statusId: "poison_dot", stacks: 1, harmful: true, mine: true }, { statusId: "slow", stacks: 1, harmful: true }]} />);
    expect(screen.getAllByRole("listitem").map((li) => li.getAttribute("data-mine"))).toEqual(["true", null]);
  });
});
