// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { lookupCopy, setCopyReporter, type CopyIssue } from "../../../i18n";
import { npcName } from "../../../i18n/npc";
import { tq } from "../../../i18n/quest";
import { createQuestSeenStore } from "./quest-seen";
import { QuestWindow, type QuestWindowProps } from "./QuestWindow";
import { LOG, quest } from "./test-helpers";

afterEach(cleanup);

const props = (over: Partial<QuestWindowProps> = {}): QuestWindowProps => ({
  phase: "ready",
  log: LOG,
  submit: { state: "idle" },
  bagFull: false,
  inline: true,
  initial: { x: 0, y: 0 },
  onClose: vi.fn(),
  onTrack: vi.fn(),
  onUntrack: vi.fn(),
  onSubmit: vi.fn(),
  onAbandon: vi.fn(),
  ...over,
});

const open = (over: Partial<QuestWindowProps> = {}): QuestWindowProps => {
  const p = props(over);
  render(<QuestWindow {...p} />);
  return p;
};

const win = (): HTMLElement => screen.getByRole("dialog", { name: tq("loc.ui.quest.title") });
const row = (id: string): HTMLElement => win().querySelector(`[data-quest-id='${id}']`) as HTMLElement;
const detail = (): HTMLElement => win().querySelector("[data-screen='UI-QUEST-002']") as HTMLElement;
const tab = (type: "main" | "side"): HTMLElement => screen.getByRole("tab", { name: new RegExp(tq(`loc.ui.quest.tab.${type}`), "u") });
const pick = (type: "main" | "side", id: string): void => {
  fireEvent.click(tab(type));
  fireEvent.click(within(row(id)).getByRole("button"));
};

describe("任务日志 UI-QUEST-001", () => {
  it("按类型分组：本阶段只有主线、支线两个页签，悬赏、试炼、周任务页签不显示", () => {
    open();
    expect(win().querySelector("[data-screen='UI-QUEST-001']")).not.toBeNull();
    expect(screen.getAllByRole("tab").map((t) => t.textContent)).toEqual([tq("loc.ui.quest.tab.main"), tq("loc.ui.quest.tab.side")]);
    expect(row("m1")).not.toBeNull();
    expect(row("s1")).toBeNull();
    fireEvent.click(tab("side"));
    expect(row("s1")).not.toBeNull();
    expect(row("s2")).not.toBeNull();
    expect(row("m1")).toBeNull();
    expect(row("b1")).toBeNull();
  });

  it("没指定任务时：主线为空就打开有任务的页签（主线全做完只剩支线时不显示空页）", () => {
    open({ log: { entries: [quest("s1", { type: "side", tracked: true }), quest("s2", { type: "side" })], trackLimit: 8 } });
    expect(tab("side").getAttribute("aria-selected")).toBe("true");
    expect(row("s1")).not.toBeNull();
  });

  it("没指定任务、主线和支线都有时仍先开主线", () => {
    open();
    expect(tab("main").getAttribute("aria-selected")).toBe("true");
  });

  it("显示已追踪条数与服务端给的追踪上限", () => {
    open();
    expect(win().textContent).toContain(tq("loc.ui.quest.tracked_count", { count: 1, limit: 8 }));
  });

  it("红点只在可提交的任务上；查看后清除，记在本地，不发服务端命令", () => {
    const seenStore = createQuestSeenStore(null, "role-1");
    open({ seenStore });
    fireEvent.click(tab("side"));
    expect(row("s1").querySelector("[data-red-dot]")).not.toBeNull();
    expect(row("s2").querySelector("[data-red-dot]")).toBeNull();
    expect(tab("side").querySelector("[data-red-dot]")).not.toBeNull();
    fireEvent.click(within(row("s1")).getByRole("button"));
    expect(row("s1").querySelector("[data-red-dot]")).toBeNull();
    expect(tab("side").querySelector("[data-red-dot]")).toBeNull();
    expect(seenStore.keys().has("s1#submittable")).toBe(true);
  });

  it("关掉再打开窗口，看过的红点不再出现", () => {
    const seenStore = createQuestSeenStore(null, "role-1");
    seenStore.add("s1#submittable");
    open({ seenStore });
    fireEvent.click(tab("side"));
    expect(row("s1").querySelector("[data-red-dot]")).toBeNull();
  });

  it("放弃确认框写明进度将清零、可重新接取", () => {
    expect(tq("loc.ui.quest.abandon_confirm.body")).toContain("进度将清零，可重新接取");
  });

  // 巡检 2026-12-29（总指挥裁定 3）：空状态也用左列表、右详情两栏与主线、支线页签，说明写在列表区，右边不写“从左边选一条”。
  it("首次空：两栏布局照旧，说明用途与获得路径写在列表区，不显示假数据", () => {
    open({ log: { entries: [], trackLimit: 8 } });
    expect(screen.getByTestId("quest-tabs").getAttribute("data-quest-state")).toBe("empty");
    expect(screen.getAllByRole("tab").map((t) => t.textContent)).toEqual([tq("loc.ui.quest.tab.main"), tq("loc.ui.quest.tab.side")]);
    expect(win().querySelector(".quest__log")?.textContent).toContain(tq("loc.ui.quest.empty"));
    expect(win().textContent).not.toContain(tq("loc.ui.quest.pick_hint"));
    expect(win().querySelector("[data-quest-id]")).toBeNull();
  });

  // UI 逐屏第 3 条（总指挥 2026-12-30）：右边详情栏原来整块空白。没有任务时居中写这里以后显示什么、去哪接任务；仍不写“从左边选一条”。
  it("首次空：右边详情栏居中放空状态，说明接取后在这里看目标与奖励", () => {
    open({ log: { entries: [], trackLimit: 8 } });
    const empty = screen.getByTestId("quest-detail-empty");
    expect(empty.textContent).toBe(tq("loc.ui.quest.detail_empty"));
    expect(screen.getByTestId("quest-detail").contains(empty)).toBe(true);
  });

  it("加载、错误、禁用三种状态", () => {
    open({ phase: "loading" });
    expect(win().querySelector(".ui-panel")?.getAttribute("data-state")).toBe("loading");
    cleanup();
    const onRetry = vi.fn();
    open({ phase: "error", errorText: "e-text", onRetry });
    expect(screen.getByRole("alert").textContent).toContain("e-text");
    cleanup();
    open({ phase: "disabled", disabledReason: "d-reason" });
    expect(win().textContent).toContain("d-reason");
  });
});

describe("任务详情 UI-QUEST-002", () => {
  it("目标与进度、奖励及其绑定说明、替代路径说明", () => {
    open();
    pick("main", "m1");
    const d = detail();
    expect(d.textContent).toContain("test.quest.m1.o1");
    expect(within(d).getByRole("progressbar", { name: "test.quest.m1.o1" }).getAttribute("aria-valuenow")).toBe("2");
    expect(d.textContent).toContain("test.item.m1.r1");
    expect(d.querySelector("[data-reward-id='m1-r1']")?.textContent).toContain(tq("loc.ui.quest.reward.bound"));
    expect(d.querySelector("[data-reward-id='m1-r2']")?.textContent).toContain(tq("loc.ui.quest.reward.unbound"));
    expect(d.textContent).toContain(tq("loc.ui.quest.alt_path"));
    expect(d.textContent).toContain("test.quest.m1.alt");
  });

  it("目标带门派视角（P2-B19）：折叠的“其余门派的解释”，展开后逐句写 门派·说话人：正文，只读、没有按钮", () => {
    const m1 = quest("m1", { type: "main", objectives: [
      { objectiveId: "o1", textKey: "test.quest.m1.o1", current: 0, required: 1, factionViews: [
        { classId: "qmj", speakerNpcId: "npc_a", textKey: "test.v01" },
        { classId: "zyw", speakerNpcId: "npc_b", textKey: "test.v02" },
      ] },
      { objectiveId: "o2", textKey: "test.quest.m1.o2", current: 0, required: 1 },
    ] });
    open({ log: { ...LOG, entries: [m1] } });
    pick("main", "m1");
    const views = within(detail()).getAllByTestId("quest-faction-views");
    expect(views).toHaveLength(1);
    const box = views[0] as HTMLElement;
    expect(box.tagName).toBe("DETAILS");
    expect(box.querySelector("summary")?.textContent).toBe(tq("loc.ui.quest.faction_views"));
    const lines = [...box.querySelectorAll("li")].map((l) => l.textContent);
    expect(lines).toEqual([
      tq("loc.ui.quest.faction_view_line", { faction: lookupCopy("loc.class.qmj.name"), speaker: npcName("npc_a"), text: "test.v01" }),
      tq("loc.ui.quest.faction_view_line", { faction: lookupCopy("loc.class.zyw.name"), speaker: npcName("npc_b"), text: "test.v02" }),
    ]);
    expect(within(box).queryByRole("button")).toBeNull();
  });

  // P2-B21 目标前置（总指挥 2026-12-26）：被前置目标锁住的目标灰显、带锁，悬停说明“先完成：<前置目标>”。字段待后端定，先按 lockedByKey（前置目标的文案键）做。
  it("锁住的目标灰显带锁，悬停说明先完成哪一条；没锁的照常", () => {
    vi.useFakeTimers();
    try {
      const m1 = quest("m1", { type: "main", objectives: [
        { objectiveId: "o1", textKey: "test.quest.m1.o1", current: 0, required: 1 },
        { objectiveId: "o2", textKey: "test.quest.m1.o2", current: 0, required: 1, lockedByKey: "test.quest.m1.o1" },
      ] });
      open({ log: { ...LOG, entries: [m1] } });
      pick("main", "m1");
      const rows = detail().querySelectorAll(".quest__objective");
      expect(rows[0]?.getAttribute("data-locked")).toBeNull();
      expect(rows[1]?.getAttribute("data-locked")).toBe("true");
      const lock = within(rows[1] as HTMLElement).getByTestId("quest-objective-lock");
      fireEvent.pointerEnter(lock);
      act(() => void vi.advanceTimersByTime(2000));
      expect(screen.getByRole("tooltip").textContent).toBe(tq("loc.ui.quest.objective.locked", { name: "test.quest.m1.o1" }));
    } finally {
      vi.useRealTimers();
    }
  });

  it("主线没有放弃按钮；支线有，放弃先确认再报告 onAbandon", () => {
    const p = open();
    pick("main", "m1");
    expect(within(detail()).queryByRole("button", { name: tq("loc.ui.quest.abandon") })).toBeNull();
    pick("side", "s2");
    fireEvent.click(within(detail()).getByRole("button", { name: tq("loc.ui.quest.abandon") }));
    const confirm = screen.getByRole("dialog", { name: tq("loc.ui.quest.abandon_confirm.title") });
    fireEvent.click(within(confirm).getByRole("button", { name: tq("loc.ui.quest.abandon") }));
    expect(p.onAbandon).toHaveBeenCalledWith("s2", expect.any(String));
  });

  it("追踪与取消追踪只报告意图", () => {
    const p = open();
    pick("main", "m1");
    fireEvent.click(within(detail()).getByRole("button", { name: tq("loc.ui.quest.untrack") }));
    expect(p.onUntrack).toHaveBeenCalledWith("m1");
    pick("side", "s2");
    fireEvent.click(within(detail()).getByRole("button", { name: tq("loc.ui.quest.track") }));
    expect(p.onTrack).toHaveBeenCalledWith("s2");
  });

  it("追踪已满（服务端上限）时追踪按钮禁用并说明", () => {
    open({ log: { entries: [quest("a", { tracked: true }), quest("b")], trackLimit: 1 } });
    pick("main", "b");
    expect(within(detail()).getByRole("button", { name: tq("loc.ui.quest.track") }).getAttribute("aria-disabled")).toBe("true");
    expect(detail().textContent).toContain(tq("loc.ui.quest.track_full", { limit: 1 }));
  });

  it("可提交的任务显示提交按钮，按下报告 onSubmit；未完成的没有提交按钮", () => {
    const p = open();
    pick("main", "m1");
    expect(within(detail()).queryByRole("button", { name: tq("loc.ui.quest.submit") })).toBeNull();
    pick("side", "s1");
    fireEvent.click(within(detail()).getByRole("button", { name: tq("loc.ui.quest.submit") }));
    expect(p.onSubmit).toHaveBeenCalledWith("s1", expect.any(String));
  });

  it("提交等待中连点只发一条", () => {
    const p = open({ submit: { state: "pending" } });
    pick("side", "s1");
    const b = within(detail()).getByRole("button", { name: tq("loc.ui.quest.submit") });
    for (let i = 0; i < 5; i += 1) fireEvent.click(b);
    expect(p.onSubmit).not.toHaveBeenCalled();
  });

  it("背包满时提交：提示奖励将进入奖励暂存", () => {
    open({ bagFull: true });
    pick("side", "s1");
    expect(detail().textContent).toContain(tq("loc.ui.quest.bag_full_stash"));
    cleanup();
    open({ bagFull: false });
    pick("side", "s1");
    expect(detail().textContent).not.toContain(tq("loc.ui.quest.bag_full_stash"));
  });

  it("文本全部来自文案键；缺键时显示键名并上报，不显示空白", () => {
    const issues: CopyIssue[] = [];
    setCopyReporter((i) => void issues.push(i));
    open({ log: { entries: [quest("u1", { titleKey: "test.quest.only_here.title" })], trackLimit: 8 } });
    expect(row("u1").textContent).toContain("test.quest.only_here.title");
    expect(issues.some((i) => i.kind === "missing-key" && i.key === "test.quest.only_here.title")).toBe(true);
    setCopyReporter(() => undefined);
  });

  it("文案表里有的键显示文案", () => {
    open({ log: { entries: [quest("x", { titleKey: "loc.ui.quest.sample.main.title" })], trackLimit: 8 } });
    expect(row("x").textContent).toContain(tq("loc.ui.quest.sample.main.title"));
  });

  it("协议没给的部分不显示：没有奖励时不出奖励栏，没有摘要键时不出摘要", () => {
    open({ log: { entries: [quest("x", { rewards: [], summaryKey: "" })], trackLimit: 8 } });
    fireEvent.click(within(row("x")).getByRole("button"));
    expect(detail().textContent).not.toContain(tq("loc.ui.quest.rewards"));
    expect(detail().querySelector(".quest__summary")).toBeNull();
  });

  it("追踪由服务端定（trackEditable=false）：详情不出追踪与取消追踪按钮", () => {
    open({ trackEditable: false });
    fireEvent.click(within(row("m1")).getByRole("button"));
    expect(within(detail()).queryByRole("button", { name: tq("loc.ui.quest.untrack") })).toBeNull();
    expect(within(detail()).queryByRole("button", { name: tq("loc.ui.quest.track") })).toBeNull();
  });

  it("放弃被拒：详情里显示调用方给的原因", () => {
    open({ abandonError: "被拒原因" });
    pick("side", "s2");
    expect(within(detail()).getByRole("alert").textContent).toBe("被拒原因");
  });
});

// P2-S07e：任务详情里，进行中的目标下方显示它的提示（hint_key）；已完成的目标不显示。
describe("任务详情：目标提示", () => {
  it("进行中的目标显示提示，已完成的不显示", () => {
    const resolve = (k: string): string => `文:${k}`;
    const m = quest("m9", { objectives: [
      { objectiveId: "m9-o1", textKey: "test.o1", current: 1, required: 1, hintKey: "loc.x.done" },
      { objectiveId: "m9-o2", textKey: "test.o2", current: 0, required: 1, hintKey: "loc.x.now" },
    ] });
    open({ log: { ...LOG, entries: [m] }, resolve });
    pick("main", "m9");
    expect([...detail().querySelectorAll("[data-testid='quest-objective-hint']")].map((h) => h.textContent)).toEqual(["文:loc.x.now"]);
  });
});

// P2-C22：手动置顶。给了 onPin 才出按钮；置顶的显示“取消置顶”；已有 8 条置顶时未置顶的禁用并写原因；出错显示原因。
describe("任务详情：手动置顶", () => {
  const pinnedEight = Array.from({ length: 8 }, (_, i) => quest(`p${i}`, { type: "main", pinned: true }));

  it("没给 onPin 不出置顶按钮", () => {
    open();
    pick("main", "m1");
    expect(within(detail()).queryByRole("button", { name: tq("loc.ui.quest.pin") })).toBeNull();
  });

  it("点置顶回调 (任务, true)；置顶的点取消回调 (任务, false)", () => {
    const onPin = vi.fn();
    open({ onPin, log: { ...LOG, entries: [quest("m1", { type: "main" }), quest("m2", { type: "main", pinned: true })] } });
    pick("main", "m1");
    fireEvent.click(within(detail()).getByRole("button", { name: tq("loc.ui.quest.pin") }));
    expect(onPin).toHaveBeenLastCalledWith("m1", true);
    pick("main", "m2");
    fireEvent.click(within(detail()).getByRole("button", { name: tq("loc.ui.quest.unpin") }));
    expect(onPin).toHaveBeenLastCalledWith("m2", false);
  });

  it("置顶已满：未置顶的禁用，写明上限", () => {
    const onPin = vi.fn();
    open({ onPin, log: { ...LOG, entries: [...pinnedEight, quest("m1", { type: "main" })] } });
    pick("main", "m1");
    fireEvent.click(within(detail()).getByRole("button", { name: tq("loc.ui.quest.pin") }));
    expect(onPin).not.toHaveBeenCalled();
    expect(detail().textContent).toContain(tq("loc.ui.quest.pin_full", { limit: 8 }));
  });

  it("置顶出错：显示原因", () => {
    open({ onPin: vi.fn(), pinError: "置顶失败了" });
    pick("main", "m1");
    expect(detail().textContent).toContain("置顶失败了");
  });
});

describe("任务详情：置顶上移下移", () => {
  it("置顶的任务出上移、下移，点了回调方向；未置顶的不出", () => {
    const onMovePin = vi.fn();
    open({ onPin: vi.fn(), onMovePin, log: { ...LOG, entries: [quest("m1", { type: "main" }), quest("m2", { type: "main", pinned: true })] } });
    pick("main", "m1");
    expect(within(detail()).queryByRole("button", { name: tq("loc.ui.quest.pin_up") })).toBeNull();
    pick("main", "m2");
    fireEvent.click(within(detail()).getByRole("button", { name: tq("loc.ui.quest.pin_up") }));
    expect(onMovePin).toHaveBeenLastCalledWith("m2", -1);
    fireEvent.click(within(detail()).getByRole("button", { name: tq("loc.ui.quest.pin_down") }));
    expect(onMovePin).toHaveBeenLastCalledWith("m2", 1);
  });

  // 总指挥 2026-12-26：到头的方向置灰（第一条不能上移，最后一条不能下移；只有一条时两个都灰）。
  it("按置顶顺序到头置灰", () => {
    const onMovePin = vi.fn();
    const entries = [quest("m1", { type: "main", pinned: true }), quest("m2", { type: "main", pinned: true })];
    open({ onPin: vi.fn(), onMovePin, pinOrder: ["m1", "m2"], log: { ...LOG, entries } });
    const btn = (key: "loc.ui.quest.pin_up" | "loc.ui.quest.pin_down") => within(detail()).getByRole("button", { name: tq(key) });
    pick("main", "m1");
    expect(btn("loc.ui.quest.pin_up").getAttribute("aria-disabled")).toBe("true");
    expect(btn("loc.ui.quest.pin_down").getAttribute("aria-disabled")).not.toBe("true");
    pick("main", "m2");
    expect(btn("loc.ui.quest.pin_up").getAttribute("aria-disabled")).not.toBe("true");
    expect(btn("loc.ui.quest.pin_down").getAttribute("aria-disabled")).toBe("true");
    fireEvent.click(btn("loc.ui.quest.pin_down"));
    expect(onMovePin).not.toHaveBeenCalled();
  });
});
