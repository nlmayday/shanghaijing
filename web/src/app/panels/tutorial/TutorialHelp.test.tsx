// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { tt } from "../../../i18n/tutorial";
import { TutorialHelp } from "./TutorialHelp";
import type { TutorialHelpEntry } from "./tutorial-model";

afterEach(cleanup);

const entry = (flowId: string, over: Partial<TutorialHelpEntry> = {}): TutorialHelpEntry => ({
  flowId,
  titleKey: `${flowId}.title`,
  descKey: `${flowId}.desc`,
  state: "done",
  ...over,
});

const ENTRIES: readonly TutorialHelpEntry[] = [
  entry("test.elite_warning", { state: "skipped" }),
  entry("test.stat_compare", { state: "done" }),
  entry("test.lock_salvage", { state: "locked", lockedReasonKey: "test.locked_late" }),
];

const row = (flowId: string): HTMLElement => screen.getByTestId(`tutorial-help-${flowId}`);

describe("帮助：重看教学", () => {
  it("精英预警、属性比较、分解与锁定各一行：教学名、说明、状态", () => {
    render(<TutorialHelp view="ready" entries={ENTRIES} onReplay={vi.fn()} />);
    expect(within(row("test.elite_warning")).getByText("test.elite_warning.title")).toBeTruthy();
    expect(within(row("test.elite_warning")).getByText(tt("loc.ui.tutorial.help.state.skipped"))).toBeTruthy();
    expect(within(row("test.stat_compare")).getByText("test.stat_compare.desc")).toBeTruthy();
    expect(within(row("test.stat_compare")).getByText(tt("loc.ui.tutorial.help.state.done"))).toBeTruthy();
  });

  it("已解锁的（含跳过过的）可以重看，点了报告这条流程", () => {
    const onReplay = vi.fn();
    render(<TutorialHelp view="ready" entries={ENTRIES} onReplay={onReplay} />);
    fireEvent.click(within(row("test.elite_warning")).getByRole("button", { name: tt("loc.ui.tutorial.help.replay") }));
    fireEvent.click(within(row("test.stat_compare")).getByRole("button", { name: tt("loc.ui.tutorial.help.replay") }));
    expect(onReplay.mock.calls).toEqual([["test.elite_warning"], ["test.stat_compare"]]);
  });

  it("未解锁的不能重看，写明解锁条件，点了不报告", () => {
    const onReplay = vi.fn();
    render(<TutorialHelp view="ready" entries={ENTRIES} onReplay={onReplay} />);
    const locked = row("test.lock_salvage");
    expect(within(locked).getAllByText("test.locked_late").length).toBeGreaterThan(0);
    fireEvent.click(within(locked).getByRole("button", { name: tt("loc.ui.tutorial.help.replay") }));
    expect(onReplay).not.toHaveBeenCalled();
  });

  it("五种状态：加载、空、错误、禁用各有说明", () => {
    const { rerender } = render(<TutorialHelp view="loading" entries={[]} onReplay={vi.fn()} />);
    expect(screen.getByRole("region", { name: tt("loc.ui.tutorial.help.title") }).dataset["state"]).toBe("loading");
    rerender(<TutorialHelp view="ready" entries={[]} onReplay={vi.fn()} />);
    expect(screen.getByText(tt("loc.ui.tutorial.help.empty"))).toBeTruthy();
    rerender(<TutorialHelp view="error" errorText="load failed" entries={[]} onReplay={vi.fn()} />);
    expect(screen.getByText("load failed")).toBeTruthy();
    rerender(<TutorialHelp view="disabled" disabledReason="in combat" entries={ENTRIES} onReplay={vi.fn()} />);
    expect(screen.getByText("in combat")).toBeTruthy();
  });
});
