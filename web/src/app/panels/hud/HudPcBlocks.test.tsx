// @vitest-environment jsdom
// DEC-2026-167 PC 布局的新区块：聊天框、系统按钮、20 格技能栏、经验条、月弧资源槽。
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { t } from "../../../i18n";
import { th } from "../../../i18n/hud";
import { Icon } from "../../../ui/Icon";
import { ChatBox } from "./ChatBox";
import type { HudChatMessage } from "./chat-types";
import { ExpBar } from "./ExpBar";
import { arcNumberText, arcValueSize, ResourceArc } from "./ResourceArc";
import { SkillBar } from "./SkillBar";
import { EMPTY_SKILL_BAR, NO_SKILL_TIP, type HudSkill } from "./skill-types";
import { SystemButtons } from "./SystemButtons";

afterEach(cleanup);

const MESSAGES: readonly HudChatMessage[] = [
  { seq: 1, channel: "combat", body: { kind: "damage_out", target: { kind: "monster", name: "", templateId: "m101" }, amount: 12 } },
  { seq: 2, channel: "system", body: { kind: "cultivation", amount: 30 } },
  { seq: 3, channel: "combat", body: { kind: "kill", target: { kind: "dummy", name: "", templateId: "" } } },
];

/** 悬停系统按钮，读出提示框文字（提示框有延迟，用假时钟推进）。 */
function hoverTip(el: HTMLElement): string {
  vi.useFakeTimers();
  fireEvent.pointerEnter(el.closest(".ui-tip-anchor") as HTMLElement);
  act(() => void vi.advanceTimersByTime(2000));
  const text = screen.getByRole("tooltip").textContent ?? "";
  vi.useRealTimers();
  return text;
}

describe("聊天框", () => {
  // 总指挥 2026-12-14：伤害与击杀只进“战斗”页签，综合页保留拾取、系统、交易等消息，不被战斗刷屏。
  it("综合页不显示战斗消息；战斗页只显示战斗消息；系统页只显示系统消息，附近页显示空状态", () => {
    render(<ChatBox phase="ready" messages={MESSAGES} />);
    const list = (): HTMLElement => screen.getByTestId("hud-chat-list");
    expect(within(list()).getAllByRole("listitem")).toHaveLength(1);
    expect(list().textContent).toContain(th("loc.ui.hud.chat.msg.cultivation", { amount: 30 }));
    fireEvent.click(screen.getByRole("tab", { name: th("loc.ui.hud.chat.tab.combat") }));
    expect(within(list()).getAllByRole("listitem")).toHaveLength(2);
    fireEvent.click(screen.getByRole("tab", { name: th("loc.ui.hud.chat.tab.system") }));
    expect(within(list()).getAllByRole("listitem")).toHaveLength(1);
    expect(list().textContent).toContain(th("loc.ui.hud.chat.msg.cultivation", { amount: 30 }));
    fireEvent.click(screen.getByRole("tab", { name: th("loc.ui.hud.chat.tab.nearby") }));
    expect(screen.queryByTestId("hud-chat-list")).toBeNull();
    expect(screen.getByText(th("loc.ui.hud.chat.empty_nearby"))).toBeTruthy();
  });

  it("没有消息时显示空状态；加载与错误各有提示", () => {
    const { rerender } = render(<ChatBox phase="ready" messages={[]} />);
    expect(screen.getByText(th("loc.ui.hud.chat.empty"))).toBeTruthy();
    rerender(<ChatBox phase="loading" messages={[]} />);
    expect(screen.getByText(th("loc.ui.hud.chat.loading"))).toBeTruthy();
    rerender(<ChatBox phase="error" messages={MESSAGES} />);
    expect(screen.getByText(th("loc.ui.hud.chat.error"))).toBeTruthy();
  });

  it("聊天输入未开放：不放占位输入框，用统一的“未开放”画法（WINDOW_SPEC 第 17 节，总指挥 2026-12-25）", () => {
    render(<ChatBox phase="ready" messages={MESSAGES} />);
    expect(screen.queryByRole("textbox")).toBeNull();
    const note = screen.getByTestId("hud-chat-unopened");
    expect(note.querySelector(".ui-unopened__tag")?.textContent).toBe(t("loc.ui.common.unopened.tag"));
    expect(note.textContent).toContain(th("loc.ui.hud.chat.input_unopened"));
  });

  it("可折叠：折叠后只剩标签条，再点展开", () => {
    render(<ChatBox phase="ready" messages={MESSAGES} />);
    fireEvent.click(screen.getByRole("button", { name: th("loc.ui.hud.chat.collapse") }));
    expect(screen.queryByTestId("hud-chat-list")).toBeNull();
    expect(screen.queryByRole("textbox")).toBeNull();
    expect(screen.getAllByRole("tab")).toHaveLength(4);
    fireEvent.click(screen.getByRole("button", { name: th("loc.ui.hud.chat.expand") }));
    expect(screen.getByTestId("hud-chat-list")).toBeTruthy();
  });

  it("只显示最近的若干条（上限来自配置）", () => {
    const many: HudChatMessage[] = Array.from({ length: 5 }, (_, i) => ({ seq: i + 1, channel: "system", body: { kind: "cultivation", amount: i + 1 } }));
    render(<ChatBox phase="ready" messages={many} maxMessages={2} />);
    const items = within(screen.getByTestId("hud-chat-list")).getAllByRole("listitem");
    expect(items).toHaveLength(2);
    expect(items[1]!.textContent).toContain(th("loc.ui.hud.chat.msg.cultivation", { amount: 5 }));
  });
});

describe("系统按钮", () => {
  it("已开放的按钮标记为开放（亮金色），未开放的标记为未开放（降低亮度）", () => {
    render(<SystemButtons phase="ready" handlers={{ settings: vi.fn() }} />);
    expect(screen.getByTestId("hud-sys-settings").getAttribute("data-open")).toBe("true");
    expect(screen.getByTestId("hud-sys-bag").getAttribute("data-open")).toBe("false");
  });

  it("8 个按钮带快捷键；只有给了回调的可用，其余置灰并提示即将开放", () => {
    const onSettings = vi.fn();
    render(<SystemButtons phase="ready" handlers={{ settings: onSettings }} />);
    const buttons = screen.getAllByRole("button");
    expect(buttons).toHaveLength(8);
    const bag = screen.getByRole("button", { name: th("loc.ui.hud.system.bag", { key: "B" }) });
    expect(bag.getAttribute("aria-disabled")).toBe("true");
    expect(hoverTip(bag)).toContain(t("loc.ui.common.unopened.text"));
    fireEvent.click(bag);
    const settings = screen.getByRole("button", { name: th("loc.ui.hud.system.name.settings") });
    expect(settings.getAttribute("aria-disabled")).toBe("false");
    fireEvent.click(settings);
    expect(onSettings).toHaveBeenCalledTimes(1);
  });
});

const skill = (slot: HudSkill["slot"], id: string): HudSkill => ({
  tip: NO_SKILL_TIP,
  skillId: id,
  slot,
  name: id,
  aimKind: "target",
  shape: { kind: "single" },
  rangeM: 2,
  unlocked: true,
  cooldownLeftMs: 0,
  cooldownTotalMs: 0,
  baseCooldownMs: 0,
  resourceShort: false,
  noTarget: false,
  outOfRange: false, offensive: true,
});

describe("20 格技能栏", () => {
  // 总指挥 2026-12-30 UI 逐屏第 8 条：两排常显，没开放的格画成淡边框空槽、不放锁；锁只给境界锁住的门派技能位。
  it("普攻之外两排 20 格：1–8 号照旧，9、0 与 Q–P 是未开放空位，显示键名、不放锁", () => {
    const bar = { ...EMPTY_SKILL_BAR, skills: [skill("basic", "a0"), skill("s1", "a1")] };
    render(<SkillBar bar={bar} phase="ready" net="ok" alive icon={(id, label) => <Icon id={id} label={label} />} onCast={vi.fn()} onAim={vi.fn()} />);
    for (const key of ["9", "0", "Q", "W", "E", "R", "T", "Y", "U", "I", "O", "P"]) {
      const cell = screen.getByTestId(`skill-slot-extra-${key.toLowerCase()}`);
      expect(cell.textContent).toContain(key);
      expect(cell.getAttribute("aria-disabled")).toBe("true");
      expect(cell.querySelector(".hud-skill__lock"), key).toBeNull();
      expect(cell.classList.contains("hud-skill--closed"), key).toBe(true);
    }
    expect(screen.getAllByTestId(/^hud-slot-skill-(?!basic|cancel|dock)/u)).toHaveLength(20);
  });
});

describe("经验条", () => {
  it("没有修为数据时显示“—”", () => {
    render(<ExpBar phase="ready" exp={null} />);
    expect(screen.getByTestId("hud-exp-value").textContent).toBe(th("loc.ui.hud.exp.none"));
  });

  it("有数据时按服务端的当前与所需显示百分比（保留两位，向下取整）", () => {
    render(<ExpBar phase="ready" exp={{ current: 376, required: 1000 }} />);
    expect(screen.getByTestId("hud-exp-value").textContent).toBe(th("loc.ui.hud.exp.percent", { value: "37.60" }));
  });

  it("门槛很高时打一只怪也看得出在涨：10/12000 显示 0.08%，不是 0.0%", () => {
    render(<ExpBar phase="ready" exp={{ current: 10, required: 12000 }} />);
    expect(screen.getByTestId("hud-exp-value").textContent).toBe(th("loc.ui.hud.exp.percent", { value: "0.08" }));
  });

  it("境界提升时修为条闪一下：带提升标记时条上有 data-flash，换一次标记重放一次（DOM 节点换新）", () => {
    const { rerender } = render(<ExpBar phase="ready" exp={{ current: 0, required: 1500, nodeUpTick: 7 }} />);
    const first = screen.getByTestId("hud-exp-track");
    expect(first.getAttribute("data-flash")).toBe("true");
    rerender(<ExpBar phase="ready" exp={{ current: 0, required: 1500, nodeUpTick: 9 }} />);
    expect(screen.getByTestId("hud-exp-track")).not.toBe(first);
  });

  it("没有提升标记时不闪", () => {
    render(<ExpBar phase="ready" exp={{ current: 10, required: 1500 }} />);
    expect(screen.getByTestId("hud-exp-track").getAttribute("data-flash")).toBeNull();
  });

  /** 悬停修为条，等过提示延迟，读游戏内提示框（ui/Tooltip，不用浏览器原生 title）。 */
  const hintOf = (): string => {
    vi.useFakeTimers();
    const bar = screen.getByTestId("hud-exp");
    expect(bar.getAttribute("title")).toBeNull();
    fireEvent.pointerEnter(bar.parentElement as HTMLElement);
    act(() => void vi.advanceTimersByTime(5_000));
    const text = screen.getByRole("tooltip").textContent ?? "";
    vi.useRealTimers();
    return text;
  };

  it("悬停提示写“修为 当前/门槛”（服务端两个整数，千分位）", () => {
    render(<ExpBar phase="ready" exp={{ current: 1234, required: 12000 }} />);
    expect(hintOf()).toBe(th("loc.ui.hud.exp.detail", { current: "1,234", required: "12,000" }));
  });

  it("未满时 data-full 为假（P2-B09c）", () => {
    render(<ExpBar phase="ready" exp={{ current: 376, required: 1000, full: false }} />);
    expect(screen.getByTestId("hud-exp").getAttribute("data-full")).toBe("false");
  });

  it("修为已满（服务端 cultivation_full）：一直显示“已满”，悬停提示需突破，样式挂在 data-full 上", () => {
    render(<ExpBar phase="ready" exp={{ current: 3500, required: 3500, full: true }} />);
    const bar = screen.getByTestId("hud-exp");
    expect(bar.getAttribute("data-full")).toBe("true");
    expect(screen.getByTestId("hud-exp-value").textContent).toBe(th("loc.ui.hud.exp.full"));
    expect(hintOf()).toBe(th("loc.ui.hud.exp.full_hint"));
  });

  it("已满只看服务端字段：当前等于所需但 full 为假时仍显示百分比与“当前/门槛”悬停", () => {
    render(<ExpBar phase="ready" exp={{ current: 1000, required: 1000, full: false }} />);
    expect(screen.getByTestId("hud-exp-value").textContent).toBe(th("loc.ui.hud.exp.percent", { value: "100.00" }));
    expect(hintOf()).toBe(th("loc.ui.hud.exp.detail", { current: "1,000", required: "1,000" }));
  });
});

describe("月弧资源槽", () => {
  it("写出“生命 当前/上限”，填充比例来自当前/上限", () => {
    render(<ResourceArc kind="hp" value={30} max={120} side="left" />);
    const arc = screen.getByTestId("hud-arc-hp");
    expect(arc.getAttribute("aria-valuenow")).toBe("30");
    expect(arc.textContent).toContain(th("loc.ui.hud.arc.hp"));
    // 数值竖排两行：当前值在上、上限在下。
    expect(screen.getByTestId("hud-arc-hp-value").textContent).toBe("30");
    expect(screen.getByTestId("hud-arc-hp-max").textContent).toBe("120");
    expect(arc.getAttribute("data-ratio")).toBe("0.25");
  });

  it("没有数据（加载中）显示“—”", () => {
    render(<ResourceArc kind="mp" value={null} max={null} side="right" />);
    expect(screen.getByTestId("hud-arc-mp").textContent).toContain(th("loc.ui.hud.exp.none"));
  });
});

describe("月弧数值按位数分档缩小字号（不伸出弧槽）", () => {
  it("三四位用正常字号；五位缩小一档（12 号）；六位及以上换成“万”单位后按显示的字数定档", () => {
    expect(arcValueSize(120, 120)).toBe("normal");
    expect(arcValueSize(9999, 9999)).toBe("normal");
    expect(arcValueSize(27640, 27640)).toBe("small");
    expect(arcValueSize(800, 27640)).toBe("small");
    expect(arcValueSize(123456, 123456)).toBe("small");
  });

  it("六位及以上以“万”为单位：保留一位小数、向下取整，当前值与上限分别换算（总指挥 2026-12-02 裁决）", () => {
    expect(arcNumberText(99999)).toBe("99999");
    expect(arcNumberText(100000)).toBe(th("loc.ui.hud.arc.wan", { n: "10" }));
    expect(arcNumberText(123456)).toBe(th("loc.ui.hud.arc.wan", { n: "12.3" }));
    expect(arcNumberText(129999)).toBe(th("loc.ui.hud.arc.wan", { n: "12.9" }));
    render(<ResourceArc kind="hp" value={80000} max={123456} side="left" />);
    expect(screen.getByTestId("hud-arc-hp-value").textContent).toBe("80000");
    expect(screen.getByTestId("hud-arc-hp-max").textContent).toBe(th("loc.ui.hud.arc.wan", { n: "12.3" }));
  });

  it("27640/27640 用缩小档渲染", () => {
    render(<ResourceArc kind="hp" value={27640} max={27640} side="left" />);
    expect(screen.getByTestId("hud-arc-hp").getAttribute("data-size")).toBe("small");
  });
});
