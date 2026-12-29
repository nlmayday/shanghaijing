// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { rid } from "../../../assets/manifest";
import { lookupCopy, t } from "../../../i18n";
import { realmNodeLabel } from "../../../i18n/realm";
import { tr } from "../../../i18n/realm-panel";
import { RealmWindow, type RealmWindowProps } from "./RealmWindow";
import type { ArtsView, RealmView } from "./realm-model";

afterEach(cleanup);

const NOW = 1_000_000;

const REALM: RealmView = {
  node: 2,
  cultivation: { current: 600, needed: 1500 },
  full: false,
  nextNode: 3,
  nextUnlocks: ["第3个核心主动与第3主动槽", "功法试修"],
  nextFreeExpand: { node: 5, bagSlots: 10, warehouseSlots: 20 },
  breakthroughEntry: null,
};

const ARTS: ArtsView = {
  manualUnlockNode: 3,
  manuals: [
    { id: "qmj_sha", nameKey: "loc.manual.qmj_sha.name", iconId: rid("SKL_QMJSHA_DEFAULT_ICON_V001"), active: true, nodes: [{ node: 3, text: "三次剑击产生破绽", unlocked: true }, { node: 5, text: "破军斩消耗破绽", unlocked: false }] },
    { id: "qmj_qing", nameKey: "loc.manual.qmj_qing.name", active: false, nodes: [{ node: 3, text: "普攻积累剑气", unlocked: true }] },
  ],
  switchCost: { free: false, amount: 1234 },
  switchReadyAtMs: null,
  slots: [
    { skillId: "qmj_a1", unlockNode: null },
    { skillId: null, unlockNode: null },
    { skillId: null, unlockNode: 3 },
  ],
  skills: [
    { id: "qmj_a1", nameKey: "loc.skill.qmj_a1.name", iconId: rid("SKL_QMJA1_DEFAULT_ICON_V001"), unlockNode: null, readyAtMs: NOW + 4_200 },
    { id: "qmj_a2", nameKey: "loc.skill.qmj_a2.name", iconId: rid("SKL_QMJA2_DEFAULT_ICON_V001"), unlockNode: null, readyAtMs: NOW + 9_000 },
    { id: "qmj_s2", nameKey: "loc.skill.qmj_s2.name", manualId: "qmj_sha", unlockNode: 5, readyAtMs: null },
  ],
  ruleViolation: null,
};

const open = (over: Partial<RealmWindowProps> = {}) => {
  const props: RealmWindowProps = {
    phase: "ready",
    initialTab: "realm",
    realm: REALM,
    arts: ARTS,
    nodeUp: null,
    nowMs: NOW,
    inCombat: false,
    outsideSafeZone: false,
    inline: true,
    initial: { x: 0, y: 0 },
    onClose: vi.fn(),
    onBreakthrough: vi.fn(),
    onDismissNodeUp: vi.fn(),
    onConfirmSwitch: vi.fn(),
    onDecision: vi.fn(),
    onDraftLoadout: vi.fn(),
    onSubmitLoadout: vi.fn(),
    ...over,
  };
  const view = render(<RealmWindow {...props} />);
  return { props, rerender: (next: Partial<RealmWindowProps>) => view.rerender(<RealmWindow {...props} {...next} />) };
};

const dialog = (): HTMLElement => screen.getByRole("dialog", { name: tr("loc.ui.realm.title") });
const toArts = (): void => {
  fireEvent.click(screen.getByRole("tab", { name: tr("loc.ui.realm.tab.arts") }));
};

describe("窗口规格（web/src/ui/WINDOW_SPEC.md）", () => {
  it("标题旁有窗口级说明“?”，两个页签都在；页签用窗口小页签", () => {
    open();
    expect(within(dialog()).getByRole("button", { name: lookupCopy("loc.ui.common.help") })).toBeTruthy();
    expect(dialog().querySelector(".ui-tabs[data-variant='window']")).not.toBeNull();
    toArts();
    expect(within(dialog()).getByRole("button", { name: lookupCopy("loc.ui.common.help") })).toBeTruthy();
  });

  it("境界页左侧是境界阶梯：五个大境界自高到低，当前大境界带四个小阶，已过的小阶标 done", () => {
    open();
    const ladder = screen.getByTestId("realm-ladder");
    const steps = ladder.querySelectorAll("[data-step]");
    expect(steps).toHaveLength(5);
    expect(steps[steps.length - 1]?.getAttribute("data-state")).toBe("current");
    const pips = ladder.querySelectorAll("[data-state='current'] [data-pip]");
    expect(pips).toHaveLength(4);
    expect(pips[0]?.getAttribute("data-pip")).toBe("done");
    expect(pips[1]?.getAttribute("data-pip")).toBe("current");
  });

  it("下一节点卡片标题写“下一节点：…”", () => {
    open();
    expect(screen.getByTestId("realm-next").textContent).toContain(tr("loc.ui.realm.next_node", { node: realmNodeLabel(3) }));
  });
});

describe("境界页 UI-REALM-001（P2 界面骨架）", () => {
  it("当前节点、修为进度、下一节点解锁内容、下一次背包与仓库免费扩容的节点，全部来自视图", () => {
    open();
    const page = dialog().querySelector("[data-screen='UI-REALM-001']") as HTMLElement;
    expect(page).not.toBeNull();
    expect(within(page).getByTestId("realm-current").textContent).toContain(realmNodeLabel(2));
    const bar = within(page).getByRole("progressbar", { name: tr("loc.ui.realm.cultivation") });
    expect(bar.getAttribute("aria-valuenow")).toBe("600");
    expect(bar.getAttribute("aria-valuemax")).toBe("1500");
    const next = within(page).getByTestId("realm-next");
    expect(next.textContent).toContain(realmNodeLabel(3));
    expect(within(next).getAllByRole("listitem").map((li) => li.textContent)).toEqual(REALM.nextUnlocks);
    expect(within(page).getByTestId("realm-expand").textContent).toBe(tr("loc.ui.realm.next_expand", { node: realmNodeLabel(5) }) + tr("loc.ui.realm.next_expand_slots", { bag: 10, warehouse: 20 }));
  });

  it("没有下一节点时说明已到最高境界；免费扩容已领完时说明", () => {
    open({ realm: { ...REALM, nextNode: null, nextUnlocks: [], nextFreeExpand: null } });
    expect(screen.getByTestId("realm-next").textContent).toBe(tr("loc.ui.realm.top"));
    expect(screen.getByTestId("realm-expand").textContent).toBe(tr("loc.ui.realm.next_expand_none"));
  });

  it("突破入口只在服务端开关给出时显示，是正式按钮、不带“临时入口”标记（总指挥 2026-12-16）；按下报告意图", () => {
    open();
    expect(screen.queryByRole("button", { name: tr("loc.ui.realm.breakthrough") })).toBeNull();
    cleanup();
    const { props } = open({ realm: { ...REALM, full: true, cultivation: { current: 1500, needed: 1500 }, breakthroughEntry: { temporary: true } } });
    expect(screen.getByTestId("realm-full").textContent).toBe(tr("loc.ui.realm.full"));
    const entry = screen.getByTestId("realm-breakthrough");
    expect(entry.textContent).not.toContain("临时");
    fireEvent.click(within(entry).getByRole("button", { name: tr("loc.ui.realm.breakthrough") }));
    expect(props.onBreakthrough).toHaveBeenCalledTimes(1);
  });

  it("修为已满时一直显示“已满”状态，突破入口关着也显示（P2-B09c）", () => {
    open({ realm: { ...REALM, full: true, cultivation: { current: 1500, needed: 1500 }, breakthroughEntry: null } });
    expect(screen.getByTestId("realm-full").textContent).toBe(tr("loc.ui.realm.full"));
    expect(screen.queryByTestId("realm-breakthrough")).toBeNull();
    cleanup();
    open();
    expect(screen.queryByTestId("realm-full")).toBeNull();
  });

  it("突破进行中按钮禁用并显示进行中；被拒时在入口下方写服务端拒绝原因", () => {
    const { rerender } = open({ realm: { ...REALM, full: true, breakthroughEntry: { temporary: true } }, breakthrough: { pending: true, error: null } });
    const entry = screen.getByTestId("realm-breakthrough");
    expect(within(entry).getByRole("button").getAttribute("aria-busy")).toBe("true");
    rerender({ realm: { ...REALM, full: true, breakthroughEntry: { temporary: true } }, breakthrough: { pending: false, error: "修为不足" } });
    expect(screen.getByTestId("realm-breakthrough").textContent).toContain("修为不足");
  });

  it("功法视图还没有（功法协议未上线）：境界页照常显示，功法页写“即将开放”", () => {
    open({ arts: null });
    expect(screen.getByTestId("realm-current")).toBeTruthy();
    toArts();
    const soon = screen.getByTestId("realm-arts-soon");
    expect(soon.textContent).toContain(tr("loc.ui.realm.arts_soon"));
    // 统一的“未开放”样式（WINDOW_SPEC 第 17 节）：小标加一行说明。
    expect(soon.querySelector(".ui-unopened__tag")?.textContent).toBe(t("loc.ui.common.unopened.tag"));
  });

  it("试炼、渡劫、追赶、月契各栏本阶段不渲染", () => {
    open({ realm: { ...REALM, full: true, breakthroughEntry: { temporary: true } } });
    for (const part of ["trial", "tribulation", "catchup", "monthly"]) expect(dialog().querySelector(`[data-realm-part='${part}']`)).toBeNull();
  });

  it("节点提升提示：属性变化（前后值）与新解锁内容都来自视图；可关闭", () => {
    const { props } = open({ nodeUp: { node: 3, attrs: [{ label: "气血上限", before: 520, after: 610 }], unlocks: ["第3主动槽"] } });
    const notice = screen.getByTestId("realm-node-up");
    expect(notice.textContent).toContain(tr("loc.ui.realm.nodeup.title", { node: realmNodeLabel(3) }));
    expect(notice.textContent).toContain("气血上限");
    expect(notice.textContent).toContain(tr("loc.ui.realm.nodeup.change", { before: 520, after: 610 }));
    expect(notice.textContent).toContain("第3主动槽");
    fireEvent.click(within(notice).getByRole("button", { name: tr("loc.ui.realm.nodeup.dismiss") }));
    expect(props.onDismissNodeUp).toHaveBeenCalledTimes(1);
  });

  it("五种状态：加载、错误（可重试）、禁用（带原因）", () => {
    open({ phase: "loading", realm: null, arts: null });
    expect(dialog().querySelector("[data-screen]")).toBeNull();
    cleanup();
    const onRetry = vi.fn();
    open({ phase: "error", errorText: "境界信息没有取到", onRetry });
    expect(dialog().textContent).toContain("境界信息没有取到");
    cleanup();
    open({ phase: "disabled", disabledReason: "数据迁移中，只读" });
    expect(dialog().textContent).toContain("数据迁移中，只读");
  });
});

describe("功法页 UI-ART-001（P2 界面骨架）", () => {
  // 总指挥 2026-12-26：左列（功法说明）超出时也要底部渐隐，原来只有右列（装配）挂了。
  it("两列内容超出可见高度时都打上“下方还有”标记", () => {
    const keys = ["scrollHeight", "clientHeight"] as const;
    const before = keys.map((k) => Object.getOwnPropertyDescriptor(HTMLElement.prototype, k));
    Object.defineProperty(HTMLElement.prototype, "scrollHeight", { configurable: true, get: () => 600 });
    Object.defineProperty(HTMLElement.prototype, "clientHeight", { configurable: true, get: () => 300 });
    try {
      open({ initialTab: "arts" });
      const cols = [...dialog().querySelectorAll(".arts__col")];
      expect(cols).toHaveLength(2);
      expect(cols.map((c) => c.hasAttribute("data-overflow"))).toEqual([true, true]);
    } finally {
      keys.forEach((k, i) => {
        const d = before[i];
        if (d === undefined) Reflect.deleteProperty(HTMLElement.prototype, k);
        else Object.defineProperty(HTMLElement.prototype, k, d);
      });
    }
  });

  it("两条功法与各自的节点说明；未获得的节点标出获得节点", () => {
    open();
    toArts();
    const page = dialog().querySelector("[data-screen='UI-ART-001']") as HTMLElement;
    expect(page).not.toBeNull();
    const manuals = within(page).getAllByTestId("art-manual");
    expect(manuals).toHaveLength(2);
    expect(manuals[0]?.textContent).toContain(lookupCopy("loc.manual.qmj_sha.name"));
    expect(manuals[0]?.textContent).toContain("三次剑击产生破绽");
    expect(manuals[0]?.textContent).toContain(tr("loc.ui.art.node_locked", { node: realmNodeLabel(5) }));
    expect(manuals[0]?.textContent).toContain(tr("loc.ui.art.active"));
    expect(manuals[1]?.textContent).toContain("普攻积累剑气");
  });

  it("切换费用、是否免费读视图；确认框列出对象、费用、结果；确认报告功法 ID 与决定", () => {
    const { props } = open({ initialTab: "arts" });
    expect(screen.getByTestId("art-switch-cost").textContent).toBe(tr("loc.ui.art.switch_cost", { amount: 1234 }));
    fireEvent.click(screen.getByRole("button", { name: tr("loc.ui.art.switch") }));
    const confirm = screen.getByRole("dialog", { name: tr("loc.ui.art.confirm.title") });
    expect(confirm.querySelector("[data-fact='object']")?.textContent).toContain(lookupCopy("loc.manual.qmj_qing.name"));
    expect(confirm.querySelector("[data-fact='cost']")?.textContent).toContain(tr("loc.ui.art.confirm.cost", { amount: 1234 }));
    expect(confirm.querySelector("[data-fact='result']")).not.toBeNull();
    fireEvent.click(within(confirm).getByRole("button", { name: tr("loc.ui.art.confirm.ok") }));
    expect(props.onConfirmSwitch).toHaveBeenCalledWith("qmj_qing");
    expect(props.onDecision).toHaveBeenCalledWith("confirm");
    expect(screen.queryByRole("dialog", { name: tr("loc.ui.art.confirm.title") })).toBeNull();
  });

  it("免费切换显示免费；取消报告决定且不切换", () => {
    const { props } = open({ initialTab: "arts", arts: { ...ARTS, switchCost: { free: true, amount: null } } });
    expect(screen.getByTestId("art-switch-cost").textContent).toBe(tr("loc.ui.art.switch_free"));
    fireEvent.click(screen.getByRole("button", { name: tr("loc.ui.art.switch") }));
    const confirm = screen.getByRole("dialog", { name: tr("loc.ui.art.confirm.title") });
    expect(confirm.querySelector("[data-fact='cost']")?.textContent).toContain(tr("loc.ui.art.confirm.cost_free"));
    fireEvent.click(within(confirm).getByRole("button", { name: lookupCopy("loc.ui.common.cancel") }));
    expect(props.onDecision).toHaveBeenCalledWith("cancel");
    expect(props.onConfirmSwitch).not.toHaveBeenCalled();
  });

  it("冷却剩余时间由绝对到期时间与 nowMs 得出；冷却中切换按钮禁用并说明", () => {
    open({ initialTab: "arts", arts: { ...ARTS, switchReadyAtMs: NOW + 125_000 } });
    const block = screen.getByTestId("art-switch-block");
    expect(block.textContent).toBe(tr("loc.ui.art.block.cooldown", { minutes: 2, seconds: 5 }));
    const button = screen.getByRole("button", { name: tr("loc.ui.art.switch") });
    expect(button.getAttribute("aria-disabled")).toBe("true");
    fireEvent.click(button);
    expect(screen.queryByRole("dialog", { name: tr("loc.ui.art.confirm.title") })).toBeNull();
  });

  // 通用按钮按下后要等状态变化才解锁；打开确认框不是命令，取消后切换按钮必须还能再按。
  it("取消切换确认后，切换按钮还能再次打开确认框", () => {
    open({ initialTab: "arts" });
    const switchButton = () => screen.getByRole("button", { name: tr("loc.ui.art.switch") });
    fireEvent.click(switchButton());
    fireEvent.click(screen.getByRole("button", { name: /取消/u }));
    fireEvent.click(switchButton());
    expect(screen.getByRole("dialog", { name: tr("loc.ui.art.confirm.title") })).toBeTruthy();
  });

  // P2-A09：切换命令的进行状态与服务端拒绝原因（文案已按错误码解好）。
  it("切换进行中：切换按钮不可用；被拒：显示服务端原因", () => {
    open({ initialTab: "arts", switchState: { pending: true, error: null } });
    expect(screen.getByRole("button", { name: tr("loc.ui.art.switch") }).getAttribute("aria-disabled")).toBe("true");
    cleanup();
    open({ initialTab: "arts", switchState: { pending: false, error: "功法切换还在冷却" } });
    expect(screen.getByTestId("art-switch-error").textContent).toBe("功法切换还在冷却");
  });

  // 2026-12-26 实测：炼气中期的号能按切换，服务端回“功法还没有解锁”。境界节点低于试修节点时先挡住并写明哪一境开放。
  it("境界未到功法试修节点：切换按钮禁用，写明开放境界", () => {
    open({ initialTab: "arts", arts: { ...ARTS, realmNode: 2, manualUnlockNode: 3 } });
    expect(screen.getByTestId("art-switch-block").textContent).toBe(tr("loc.ui.art.block.manual_locked", { node: realmNodeLabel(3) }));
    expect(screen.getByRole("button", { name: tr("loc.ui.art.switch") }).getAttribute("aria-disabled")).toBe("true");
  });

  it("战斗中与安全区外：切换按钮禁用并说明原因", () => {
    open({ initialTab: "arts", inCombat: true });
    expect(screen.getByTestId("art-switch-block").textContent).toBe(tr("loc.ui.art.block.combat"));
    expect(screen.getByRole("button", { name: tr("loc.ui.art.switch") }).getAttribute("aria-disabled")).toBe("true");
    cleanup();
    open({ initialTab: "arts", outsideSafeZone: true });
    expect(screen.getByTestId("art-switch-block").textContent).toBe(tr("loc.ui.art.block.outside_safe_zone"));
  });

  it("功法尚未开启时显示首次空说明（开启节点来自视图）", () => {
    open({ initialTab: "arts", arts: { ...ARTS, manuals: [] } });
    expect(screen.getByTestId("art-first-empty").textContent).toBe(tr("loc.ui.art.first_empty", { node: realmNodeLabel(3) }));
  });
});

describe("技能装配（P2 界面骨架）", () => {
  it("已装配槽、未解锁槽与未解锁技能各标出解锁节点", () => {
    open({ initialTab: "arts" });
    const slots = screen.getAllByTestId("art-slot");
    expect(slots).toHaveLength(3);
    expect(slots[0]?.textContent).toContain(lookupCopy("loc.skill.qmj_a1.name"));
    // 总指挥 2026-12-30 UI 逐屏第 1 条：格里只放锁和短字，完整解锁条件放悬停提示与读屏名（原来长字溢出格子、两格连成一串）。
    const full = tr("loc.ui.art.slot_locked", { node: realmNodeLabel(3) });
    expect(slots[2]?.textContent).toBe(tr("loc.ui.art.slot_locked_short"));
    expect(slots[2]?.getAttribute("title")).toBe(full);
    expect(slots[2]?.getAttribute("aria-label")).toBe(full);
    expect(slots[2]?.querySelector(".arts__slot-lock")).not.toBeNull();
    const locked = screen.getAllByTestId("art-skill").find((s) => s.dataset["skillId"] === "qmj_s2") as HTMLElement;
    expect(locked.textContent).toContain(tr("loc.ui.art.skill_locked", { node: realmNodeLabel(5) }));
    expect(locked.getAttribute("aria-disabled")).toBe("true");
  });

  it("点技能装入空槽、点槽卸下，只改草稿并报告草稿；保存报告装配意图", () => {
    const { props } = open({ initialTab: "arts" });
    const a2 = screen.getAllByTestId("art-skill").find((s) => s.dataset["skillId"] === "qmj_a2") as HTMLElement;
    fireEvent.click(a2);
    expect(props.onDraftLoadout).toHaveBeenLastCalledWith(["qmj_a1", "qmj_a2", null]);
    fireEvent.click(screen.getAllByTestId("art-slot")[0] as HTMLElement);
    expect(props.onDraftLoadout).toHaveBeenLastCalledWith([null, "qmj_a2", null]);
    fireEvent.click(screen.getByRole("button", { name: tr("loc.ui.art.submit") }));
    expect(props.onSubmitLoadout).toHaveBeenCalledWith([null, "qmj_a2", null]);
  });

  it("服务端或校验给出违反的装配规则：不能保存，并说明是哪条规则", () => {
    const { props } = open({ initialTab: "arts", arts: { ...ARTS, ruleViolation: "另一功法的浅层主动最多装配 1 个" } });
    expect(screen.getByTestId("art-violation").textContent).toBe(tr("loc.ui.art.violation", { rule: "另一功法的浅层主动最多装配 1 个" }));
    const submit = screen.getByRole("button", { name: tr("loc.ui.art.submit") });
    expect(submit.getAttribute("aria-disabled")).toBe("true");
    fireEvent.click(submit);
    expect(props.onSubmitLoadout).not.toHaveBeenCalled();
  });

  it("战斗中不能保存装配并说明", () => {
    open({ initialTab: "arts", inCombat: true });
    expect(screen.getByTestId("art-loadout-block").textContent).toBe(tr("loc.ui.art.loadout_combat"));
    expect(screen.getByRole("button", { name: tr("loc.ui.art.submit") }).getAttribute("aria-disabled")).toBe("true");
  });

  it("技能冷却按绝对到期时间显示；换功法或换装配后显示不被刷新", () => {
    const { rerender } = open({ initialTab: "arts" });
    const cd = (id: string): string => (screen.getAllByTestId("art-skill").find((s) => s.dataset["skillId"] === id)?.querySelector("[data-testid='art-skill-cd']")?.textContent ?? "");
    expect(cd("qmj_a1")).toBe(tr("loc.ui.art.skill_cd", { seconds: 5 }));
    expect(cd("qmj_a2")).toBe(tr("loc.ui.art.skill_cd", { seconds: 9 }));
    const swapped: ArtsView = {
      ...ARTS,
      manuals: ARTS.manuals.map((m) => ({ ...m, active: !m.active })),
      slots: [{ skillId: "qmj_a2", unlockNode: null }, { skillId: "qmj_a1", unlockNode: null }, { skillId: null, unlockNode: 3 }],
    };
    rerender({ arts: swapped });
    expect(cd("qmj_a1")).toBe(tr("loc.ui.art.skill_cd", { seconds: 5 }));
    expect(cd("qmj_a2")).toBe(tr("loc.ui.art.skill_cd", { seconds: 9 }));
    expect(screen.getAllByTestId("art-slot")[0]?.textContent).toContain(lookupCopy("loc.skill.qmj_a2.name"));
  });
});
