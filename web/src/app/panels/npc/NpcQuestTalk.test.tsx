// @vitest-environment jsdom
// NPC 任务行与任务对白（P2-C08）：任务列在服务上方；点任务先逐屏看对白，最后一屏是“接受任务 / 交付任务”。
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { tn } from "../../../i18n/npc-menu";
import type { NpcQuestRowView } from "./npc-quest-view";
import { NpcMenuWindow, type NpcMenuWindowProps } from "./NpcMenuWindow";
import { NpcQuestTalk, type NpcQuestTalkProps } from "./NpcQuestTalk";

afterEach(cleanup);

const QUESTS: readonly NpcQuestRowView[] = [
  { questId: "mq101", label: "初到青丘", action: "submit", tag: "可交付", locked: false, reason: "" },
  { questId: "mq103", label: "山下来客", action: "accept", tag: "需达到第 2 节点", locked: true, reason: "境界达到第 2 节点后才能接取。" },
];

const win = (over: Partial<NpcMenuWindowProps> = {}) => {
  const onQuest = vi.fn();
  const props: NpcMenuWindowProps = { title: "陆沉舟", greeting: "来了？", bust: null, phase: "ready", rows: [], quests: QUESTS, onQuest, inline: true, initial: { x: 0, y: 0 }, onClose: vi.fn(), onChoose: vi.fn(), ...over };
  render(<NpcMenuWindow {...props} />);
  return { onQuest };
};

describe("NPC 窗口里的任务行", () => {
  it("任务列在服务上方，行尾写状态；点可用的回调任务 ID，锁住的不回调并写原因", () => {
    const { onQuest } = win();
    const items = screen.getAllByRole("menuitem");
    expect(items.map((i) => i.textContent)).toEqual(["初到青丘可交付", "山下来客需达到第 2 节点"]);
    fireEvent.click(items[0]!);
    expect(onQuest).toHaveBeenCalledWith("mq101");
    fireEvent.click(items[1]!);
    expect(onQuest).toHaveBeenCalledTimes(1);
    expect(items[1]!.getAttribute("aria-disabled")).toBe("true");
  });

  it("没有服务、只有任务的 NPC 也显示任务行", () => {
    win({ rows: [] });
    expect(screen.getByTestId("npc-quests")).toBeTruthy();
  });

  it("给了 talk 时用它替换招呼和菜单", () => {
    win({ talk: <p>对白中</p> });
    expect(screen.queryByText("来了？")).toBeNull();
    expect(screen.queryAllByRole("menuitem")).toHaveLength(0);
    expect(screen.getByText("对白中")).toBeTruthy();
  });
});

const talk = (over: Partial<NpcQuestTalkProps> = {}) => {
  const onConfirm = vi.fn();
  const onBack = vi.fn();
  const props: NpcQuestTalkProps = { lines: [{ speaker: "陆沉舟", text: "第一屏" }, { speaker: "陆沉舟", text: "第二屏" }], action: "submit", button: { state: "idle" }, onConfirm, onBack, ...over };
  render(<NpcQuestTalk {...props} />);
  return { onConfirm, onBack };
};

describe("任务对白", () => {
  it("逐屏显示，最后一屏才有交付按钮；点了回调", () => {
    const { onConfirm } = talk();
    expect(screen.getByText("第一屏")).toBeTruthy();
    expect(screen.queryByRole("button", { name: tn("loc.ui.npc.quest.submit") })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: tn("loc.ui.npc.quest.next") }));
    expect(screen.getByText("第二屏")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: tn("loc.ui.npc.quest.submit") }));
    expect(onConfirm).toHaveBeenCalledTimes(1);
  });

  // 埋点 dialogue.line.presented（C.md 接线清单第 5 组）：每屏出现时报一次下标，同一屏不重复报。
  it("每屏出现时报一次下标", () => {
    const onLinePresented = vi.fn();
    talk({ onLinePresented });
    expect(onLinePresented.mock.calls).toEqual([[0]]);
    fireEvent.click(screen.getByRole("button", { name: tn("loc.ui.npc.quest.next") }));
    expect(onLinePresented.mock.calls).toEqual([[0], [1]]);
  });

  it("没有对白直接给按钮；接取用“接受任务”；可以返回菜单", () => {
    const { onBack } = talk({ lines: [], action: "accept" });
    expect(screen.getByRole("button", { name: tn("loc.ui.npc.quest.accept") })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: tn("loc.ui.npc.quest.back") }));
    expect(onBack).toHaveBeenCalledTimes(1);
  });

  it("命令出错时按钮显示原因", () => {
    talk({ lines: [], button: { state: "error", errorText: "任务栏已满" } });
    expect(screen.getByText("任务栏已满")).toBeTruthy();
  });
});

describe("任务对白：对白选择（P2-S07f）", () => {
  it("最后一屏出选项按钮，点了回调选项 ID，不出确认按钮", () => {
    const onChoose = vi.fn();
    talk({ lines: [{ speaker: "陆沉舟", text: "可愿同行？" }], action: "choose", options: [{ optionId: "o1", label: "愿意" }, { optionId: "o2", label: "点头" }], onChoose });
    expect(screen.queryByRole("button", { name: tn("loc.ui.npc.quest.accept") })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "点头" }));
    expect(onChoose).toHaveBeenCalledWith("o2");
  });
});

describe("门派视角屏（P2-B19）", () => {
  it("带标签的屏在说话人上方写标签（如“青冥剑宗传讯”）；不带的屏不出标签", () => {
    talk({ lines: [{ speaker: "陆沉舟", text: "第一屏" }, { speaker: "闻溪照", text: "门派一句", tag: "青冥剑宗传讯" }] });
    expect(screen.queryByTestId("npc-talk-tag")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: tn("loc.ui.npc.quest.next") }));
    expect(screen.getByTestId("npc-talk-tag").textContent).toBe("青冥剑宗传讯");
    expect(screen.getByTestId("npc-quest-talk").textContent).toContain("门派一句");
  });
});
