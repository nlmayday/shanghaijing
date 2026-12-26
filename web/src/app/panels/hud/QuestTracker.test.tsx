// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { th } from "../../../i18n/hud";
import config from "./hud-config.json";
import { QuestTracker, type QuestTrackerProps } from "./QuestTracker";
import type { HudQuestTrack, HudQuestTracker } from "./quest-tracker-types";

afterEach(cleanup);

const track = (questId: string, over: Partial<HudQuestTrack> = {}): HudQuestTrack => ({
  questId,
  titleKey: `test.track.${questId}.title`,
  objectiveKey: `test.track.${questId}.objective`,
  current: 1,
  required: 3,
  submittable: false,
  ...over,
});

const EIGHT = Array.from({ length: 8 }, (_, i) => track(`q${i + 1}`));

const ready = (over: Partial<HudQuestTracker> = {}): HudQuestTracker => ({ phase: "ready", entries: EIGHT.slice(0, 2), navigatingId: null, navigationFailed: false, ...over }) as HudQuestTracker;

const show = (tracker: HudQuestTracker, over: Partial<QuestTrackerProps> = {}): QuestTrackerProps => {
  const p: QuestTrackerProps = { tracker, onNavigate: vi.fn(), ...over };
  render(<QuestTracker {...p} />);
  return p;
};

const entries = (): HTMLElement[] => screen.queryAllByTestId("hud-quest-entry");

describe("HUD 任务追踪", () => {
  it("默认展开 3 条（配置）；可追踪 8 条，其余收成一行“另有 N 条”，点开后全部展开，可再收起", () => {
    expect(config.questTrackerVisible).toBe(3);
    show(ready({ entries: EIGHT }));
    expect(entries()).toHaveLength(3);
    const more = screen.getByRole("button", { name: th("loc.ui.hud.quest.more", { count: 5 }) });
    expect(more.getAttribute("aria-expanded")).toBe("false");
    fireEvent.click(more);
    expect(entries()).toHaveLength(8);
    const less = screen.getByRole("button", { name: th("loc.ui.hud.quest.less") });
    expect(less.getAttribute("aria-expanded")).toBe("true");
    fireEvent.click(less);
    expect(entries()).toHaveLength(3);
  });

  it("条数不超过展开数时没有“另有 N 条”", () => {
    show(ready({ entries: EIGHT.slice(0, 3) }));
    expect(screen.getByTestId("hud-quest-tracker").querySelector("[aria-expanded]")).toBeNull();
  });

  it("可见条数由调用方传入时按传入的显示", () => {
    show(ready({ entries: EIGHT }), { visible: 5 });
    expect(entries()).toHaveLength(5);
  });

  it("每条显示标题、目标与进度；可提交的标明可提交", () => {
    show(ready({ entries: [track("a", { current: 2, required: 5 }), track("b", { current: 3, required: 3, submittable: true })] }));
    const [a, b] = entries();
    expect(a?.textContent).toContain("test.track.a.title");
    expect(a?.textContent).toContain("test.track.a.objective");
    expect(a?.textContent).toContain(th("loc.ui.hud.quest.progress", { current: 2, required: 5 }));
    expect(b?.textContent).toContain(th("loc.ui.hud.quest.submittable"));
  });

  // P2-B21 目标前置：当前目标被锁时灰显带锁，悬停（title）说明先完成哪一条，不显示进度。
  it("当前目标被锁：灰显带锁，说明先完成哪一条，不显示进度", () => {
    show(ready({ entries: [track("q1", { lockedByKey: "test.track.q1.prev" })] }));
    const e = entries()[0]!;
    expect(e.getAttribute("data-locked")).toBe("true");
    const lock = e.querySelector("[data-testid='hud-quest-lock']");
    expect(lock?.getAttribute("title")).toBe(th("loc.ui.hud.quest.locked", { name: "test.track.q1.prev" }));
    expect(e.textContent).not.toContain(th("loc.ui.hud.quest.progress", { current: 1, required: 3 }));
  });

  it("被锁但查不到前置目标（空串）：只说先完成前面的目标，不出半句", () => {
    show(ready({ entries: [track("q1", { lockedByKey: "" })] }));
    const lock = entries()[0]!.querySelector("[data-testid='hud-quest-lock']");
    expect(lock?.getAttribute("title")).toBe(th("loc.ui.hud.quest.locked_plain"));
  });

  it("点条目报告 onNavigate（寻路由世界层做）", () => {
    const p = show(ready());
    fireEvent.click(entries()[1] as HTMLElement);
    expect(p.onNavigate).toHaveBeenCalledWith("q2");
  });

  it("寻路中标出正在去的条目；连续重算失败时停止并提示", () => {
    show(ready({ navigatingId: "q1" }));
    expect(entries()[0]?.textContent).toContain(th("loc.ui.hud.quest.navigating"));
    cleanup();
    show(ready({ navigatingId: "q1", navigationFailed: true }));
    expect(entries()[0]?.textContent).toContain(th("loc.ui.hud.quest.nav_stopped"));
    expect(screen.getByRole("alert").textContent).toContain(th("loc.ui.hud.quest.nav_failed"));
  });

  it("可提交的任务点条目：提示回去找交付人，不报寻路失败", () => {
    show(ready({ navigatingId: "q1", navigationFailed: true, navigationCompleted: true }));
    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.getByRole("status").textContent).toContain(th("loc.ui.hud.quest.nav_completed"));
  });

  it("空：说明在任务日志里选择追踪", () => {
    show(ready({ entries: [] }));
    expect(entries()).toHaveLength(0);
    expect(screen.getByTestId("hud-quest-tracker").textContent).toContain(th("loc.ui.hud.quest.empty"));
  });

  it("空：给了打开任务日志的回调时，放一个“打开任务日志”按钮直接去选（界面盘点 2026-12-25：空态只有一行小字）", () => {
    const onOpenLog = vi.fn();
    show(ready({ entries: [] }), { onOpenLog });
    fireEvent.click(screen.getByRole("button", { name: th("loc.ui.hud.quest.open_log") }));
    expect(onOpenLog).toHaveBeenCalledTimes(1);
  });

  it("空：没给回调时不放按钮", () => {
    show(ready({ entries: [] }));
    expect(screen.queryByRole("button", { name: th("loc.ui.hud.quest.open_log") })).toBeNull();
  });

  it("加载与错误：不显示假条目", () => {
    show(ready({ phase: "loading" }));
    expect(entries()).toHaveLength(0);
    expect(screen.getByTestId("hud-quest-tracker").textContent).toContain(th("loc.ui.hud.quest.loading"));
    cleanup();
    show(ready({ phase: "error" }));
    expect(entries()).toHaveLength(0);
    expect(screen.getByTestId("hud-quest-tracker").textContent).toContain(th("loc.ui.hud.quest.error"));
  });

  it("禁用：条目照常显示但点了不寻路，并说明原因", () => {
    const p = show(ready({ phase: "disabled", disabledReason: "dead" }));
    fireEvent.click(entries()[0] as HTMLElement);
    expect(p.onNavigate).not.toHaveBeenCalled();
    expect(screen.getByTestId("hud-quest-tracker").textContent).toContain("dead");
  });

  it("文案键由解析函数取；缺键时显示键名（不空白）", () => {
    show(ready({ entries: [track("k")] }), { resolve: (k) => (k === "test.track.k.title" ? "T" : k) });
    expect(entries()[0]?.textContent).toContain("T");
    expect(entries()[0]?.textContent).toContain("test.track.k.objective");
  });
});

// P2-S07e：当前目标的系统提示或旁白（hint_key）显示在目标下方；没有提示不占行。
describe("HUD 任务追踪：目标提示", () => {
  it("有提示键时在目标下方显示提示文案；没有时不显示", () => {
    const resolve = (k: string): string => `文:${k}`;
    show(ready({ entries: [track("a", { hintKey: "loc.dialogue.mq102.m01" }), track("b")] }), { resolve });
    const hints = screen.queryAllByTestId("hud-quest-hint");
    expect(hints.map((h) => h.textContent)).toEqual(["文:loc.dialogue.mq102.m01"]);
  });
});
