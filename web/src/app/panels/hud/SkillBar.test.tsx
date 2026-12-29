// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { th } from "../../../i18n/hud";
import config from "./hud-config.json";
import { SkillBar, type SkillBarProps } from "./SkillBar";
import { EMPTY_SKILL_BAR, NO_SKILL_TIP, type AimPreview, type HudSkill, type HudSkillBar, type SkillCast } from "./skill-types";

// jsdom 没有 PointerEvent：用带 clientX/clientY 的 MouseEvent 子类顶替。
class FakePointerEvent extends MouseEvent {
  readonly pointerId: number;
  readonly pointerType: string;
  constructor(type: string, init: MouseEventInit & { pointerId?: number; pointerType?: string } = {}) {
    super(type, { bubbles: true, cancelable: true, ...init });
    this.pointerId = init.pointerId ?? 1;
    this.pointerType = init.pointerType ?? "touch";
  }
}

const base = (over: Partial<HudSkill>): HudSkill => ({
  skillId: "qmj_a1",
  slot: "s1",
  tip: NO_SKILL_TIP,
  name: "破军斩",
  aimKind: "direction",
  shape: { kind: "sector", radiusM: 2.5, angleDeg: 90 },
  rangeM: 2.5,
  unlocked: true,
  cooldownLeftMs: 0,
  cooldownTotalMs: 0,
  resourceShort: false,
  noTarget: false,
  outOfRange: false, offensive: true,
  baseCooldownMs: 0,
  ...over,
});

const SKILLS: readonly HudSkill[] = [
  base({ skillId: "qmj_a0", slot: "basic", aimKind: "target", shape: { kind: "single" }, name: "御剑普攻" }),
  base({}),
  base({ skillId: "qmj_a2", slot: "s2", name: "御剑突进", shape: { kind: "dash", lengthM: 6 } }),
  base({ skillId: "qmj_q2", slot: "s3", name: "青冥剑阵", aimKind: "ground", shape: { kind: "circle", radiusM: 2.5 } }),
];
const BAR: HudSkillBar = { ...EMPTY_SKILL_BAR, skills: SKILLS };

function show(over: Partial<SkillBarProps> = {}) {
  const casts: SkillCast[] = [];
  const aims: (AimPreview | null)[] = [];
  const props: SkillBarProps = {
    bar: BAR,
    phase: "ready",
    net: "ok",
    alive: true,
    icon: (_id, label) => <span aria-label={label} role="img" />,
    onCast: (c) => casts.push(c),
    onAim: (p) => aims.push(p),
    ...over,
  };
  const view = render(<SkillBar {...props} />);
  return { ...view, casts, aims, props, update: (next: Partial<SkillBarProps>) => view.rerender(<SkillBar {...{ ...props, ...next }} />) };
}

// 拖满程的像素（hud-config.json 的 aimMaxPx）；jsdom 里 --u 取不到，按 1 处理。
const AIM_MAX = config.aimMaxPx;
const key = (id: string): HTMLElement => screen.getByTestId(`skill-key-${id}`);
const pointer = (el: Element, type: string, x: number, y: number): void => {
  act(() => {
    el.dispatchEvent(new FakePointerEvent(type, { clientX: x, clientY: y }));
  });
};

beforeEach(() => {
  vi.useFakeTimers();
  vi.stubGlobal("PointerEvent", FakePointerEvent);
  // 取消区的屏幕位置：x 300–380、y 0–80。
  vi.spyOn(Element.prototype, "getBoundingClientRect").mockImplementation(function (this: Element) {
    const inCancel = this.getAttribute("data-testid") === "skill-cancel";
    return { x: 0, y: 0, left: inCancel ? 300 : 0, top: 0, right: inCancel ? 380 : 56, bottom: inCancel ? 80 : 56, width: 56, height: 56, toJSON: () => ({}) };
  });
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("UI-HUD-003 技能区：按钮与状态", () => {
  it("显示普攻键和三个门派技能键，按钮名是技能名；4–8 号是未开放的技能位，其余 12 格（9、0、Q–P）暂未开放", () => {
    show();
    const locked = th("loc.ui.hud.skill.slot_locked");
    const closed = th("loc.ui.hud.skill.slot_closed");
    expect(screen.getAllByRole("button").map((b) => b.getAttribute("aria-label"))).toEqual(["御剑普攻", "破军斩", "御剑突进", "青冥剑阵", locked, locked, locked, locked, locked, ...Array<string>(12).fill(closed)]);
    expect(screen.getByTestId("hud-skillbar").getAttribute("aria-label")).toBe(th("loc.ui.hud.skill.label"));
    for (const id of ["qmj_a0", "qmj_a1", "qmj_a2", "qmj_q2"]) expect(key(id).getAttribute("data-state")).toBe("ready");
  });

  it("冷却中：显示向上取整的剩余秒数，键被标为禁用；点它显示原因，不提交", () => {
    const h = show({ bar: { ...BAR, skills: [BAR.skills[0]!, base({ cooldownLeftMs: 2300, cooldownTotalMs: 5000 })] } });
    expect(key("qmj_a1").getAttribute("data-state")).toBe("cooldown");
    expect(key("qmj_a1").getAttribute("aria-disabled")).toBe("true");
    expect(screen.getByTestId("skill-cd-qmj_a1").textContent).toBe("3");
    pointer(key("qmj_a1"), "pointerdown", 10, 10);
    pointer(key("qmj_a1"), "pointerup", 10, 10);
    expect(screen.getByTestId("hud-reason").textContent).toBe(th("loc.ui.hud.skill.cooldown", { seconds: 3 }));
    expect(h.casts).toEqual([]);
  });

  it("动作锁定叠加冷却：键仍标动作锁定、禁用，但冷却读数与遮罩照常显示（总指挥 2026-12-18）", () => {
    show({ bar: { ...BAR, skills: [BAR.skills[0]!, base({ cooldownLeftMs: 2300, cooldownTotalMs: 5000 })], casting: true } });
    expect(key("qmj_a1").getAttribute("data-state")).toBe("action-locked");
    expect(key("qmj_a1").getAttribute("aria-disabled")).toBe("true");
    expect(key("qmj_a1").getAttribute("data-cooling")).toBe("true");
    expect(screen.getByTestId("skill-cd-qmj_a1").textContent).toBe("3");
  });

  it("动作锁定、没在冷却的键只显示锁定：没有冷却读数与遮罩", () => {
    show({ bar: { ...BAR, skills: [BAR.skills[0]!, base({})], casting: true } });
    expect(key("qmj_a1").getAttribute("data-state")).toBe("action-locked");
    expect(key("qmj_a1").getAttribute("data-cooling")).toBeNull();
    expect(screen.queryByTestId("skill-cd-qmj_a1")).toBeNull();
  });

  it("未解锁的键即使带冷却数据也不显示读数", () => {
    show({ bar: { ...BAR, skills: [base({ unlocked: false, cooldownLeftMs: 2300, cooldownTotalMs: 5000 })] } });
    expect(key("qmj_a1").getAttribute("data-state")).toBe("locked");
    expect(screen.queryByTestId("skill-cd-qmj_a1")).toBeNull();
  });

  it("冷却读数随展示数据更新；就绪后恢复可用", () => {
    const h = show({ bar: { ...BAR, skills: [base({ cooldownLeftMs: 2300, cooldownTotalMs: 5000 })] } });
    h.update({ bar: { ...BAR, skills: [base({ cooldownLeftMs: 900, cooldownTotalMs: 5000 })] } });
    expect(screen.getByTestId("skill-cd-qmj_a1").textContent).toBe("1");
    h.update({ bar: { ...BAR, skills: [base({})] } });
    expect(screen.queryByTestId("skill-cd-qmj_a1")).toBeNull();
    expect(key("qmj_a1").getAttribute("data-state")).toBe("ready");
  });

  const reasons: readonly [string, Partial<HudSkill>, Partial<SkillBarProps>, string][] = [
    ["资源不足", { resourceShort: true }, {}, th("loc.ui.hud.skill.no_resource")],
    ["超距", { outOfRange: true }, {}, th("loc.ui.hud.skill.out_of_range")],
    ["缺目标", { noTarget: true }, {}, th("loc.ui.hud.skill.no_target")],
    ["未解锁", { unlocked: false }, {}, th("loc.ui.hud.skill.locked")],
    ["动作锁定", {}, { bar: { ...BAR, skills: [base({})], casting: true } }, th("loc.ui.hud.skill.action_locked")],
    ["已倒下", {}, { alive: false }, th("loc.ui.hud.skill.dead")],
    ["安全区内的攻击技能", {}, { inSafeZone: true }, th("loc.ui.hud.skill.safe_zone")],
  ];
  it.each(reasons)("%s：键禁用，点按显示原因，不提交", (_n, skill, props, text) => {
    const h = show({ bar: { ...BAR, skills: [base(skill)] }, ...props });
    expect(key("qmj_a1").getAttribute("aria-disabled")).toBe("true");
    pointer(key("qmj_a1"), "pointerdown", 10, 10);
    pointer(key("qmj_a1"), "pointerup", 10, 10);
    expect(screen.getByTestId("hud-reason").textContent).toBe(text);
    expect(h.casts).toEqual([]);
    act(() => void vi.advanceTimersByTime(3000));
    expect(screen.queryByTestId("hud-reason")).toBeNull();
  });

  it("重连中与已断开：所有技能键禁用，原因是 skillLockReason 的文案；恢复后可用", () => {
    const h = show({ net: "reconnecting" });
    for (const id of ["qmj_a0", "qmj_a1", "qmj_a2", "qmj_q2"]) {
      expect(key(id).getAttribute("aria-disabled")).toBe("true");
      expect(key(id).getAttribute("data-state")).toBe("net-locked");
    }
    pointer(key("qmj_a1"), "pointerdown", 1, 1);
    pointer(key("qmj_a1"), "pointerup", 1, 1);
    expect(screen.getByTestId("hud-reason").textContent).toBe(th("loc.ui.hud.skill.net_locked"));
    h.update({ net: "down" });
    expect(key("qmj_a1").getAttribute("data-state")).toBe("net-locked");
    h.update({ net: "ok" });
    expect(key("qmj_a1").getAttribute("data-state")).toBe("ready");
    expect(h.casts).toEqual([]);
  });
  // P2-C12：被控时技能键显示“被控”，点它显示原因、不提交；沉默时普攻照常。
  it("被沉默：技能键标“被控”并在键面写出，点它显示原因不提交；普攻照常；控制解除后恢复", () => {
    const h = show({ control: "silence" });
    expect(key("qmj_a1").getAttribute("data-state")).toBe("controlled");
    expect(key("qmj_a1").textContent).toContain(th("loc.ui.hud.skill.controlled"));
    expect(key("qmj_a0").getAttribute("data-state")).toBe("ready");
    pointer(key("qmj_a1"), "pointerdown", 1, 1);
    pointer(key("qmj_a1"), "pointerup", 1, 1);
    expect(screen.getByTestId("hud-reason").textContent).toBe(th("loc.ui.hud.skill.controlled"));
    expect(h.casts).toEqual([]);
    h.update({ control: null });
    expect(key("qmj_a1").getAttribute("data-state")).toBe("ready");
  });
});

// P2-C12 客户端预备：二段释放与条件技能的键面（字段按草案，生成代码到了只做接线）。
describe("UI-HUD-003 技能区：二段释放与条件技能（P2-C12）", () => {
  it("二段窗口开着：键面写“再放”和剩余秒数，可以按，点一下提交同一个技能；不显示冷却遮罩", () => {
    const h = show({ bar: { ...BAR, skills: [BAR.skills[0]!, base({ recastLeftMs: 2300, recastTotalMs: 4000, cooldownLeftMs: 3000, cooldownTotalMs: 5000 })] } });
    expect(key("qmj_a1").getAttribute("data-state")).toBe("recast");
    expect(key("qmj_a1").getAttribute("aria-disabled")).toBe("false");
    expect(screen.getByTestId("skill-recast-qmj_a1").textContent).toBe(`${th("loc.ui.hud.skill.recast_short")}3`);
    expect(screen.queryByTestId("skill-cd-qmj_a1")).toBeNull();
    pointer(key("qmj_a1"), "pointerdown", 10, 10);
    pointer(key("qmj_a1"), "pointerup", 10, 10);
    expect(h.casts).toEqual([{ skillId: "qmj_a1", aim: { kind: "quick" } }]);
  });

  it("二段窗口开着时被硬控：键禁用、点它说受控，窗口倒计时照常显示（服务端窗口继续计时，F04 回 SKILL_ACTION_LOCKED）", () => {
    const h = show({ control: "hard", bar: { ...BAR, skills: [BAR.skills[0]!, base({ recastLeftMs: 2300, recastTotalMs: 4000 })] } });
    expect(key("qmj_a1").getAttribute("data-state")).toBe("controlled");
    expect(key("qmj_a1").getAttribute("aria-disabled")).toBe("true");
    expect(screen.getByTestId("skill-recast-qmj_a1").textContent).toBe(`${th("loc.ui.hud.skill.recast_short")}3`);
    expect(screen.queryByTestId("skill-cd-qmj_a1")).toBeNull();
    pointer(key("qmj_a1"), "pointerdown", 10, 10);
    pointer(key("qmj_a1"), "pointerup", 10, 10);
    expect(h.casts).toEqual([]);
    expect(screen.getByTestId("hud-reason").textContent).toBe(th("loc.ui.hud.skill.controlled"));
  });

  it("冷却中被控：键面只显示冷却秒数，不叠“被控”字样（两者同占键面；受控由禁用态与点按原因表达）", () => {
    show({ control: "hard", bar: { ...BAR, skills: [BAR.skills[0]!, base({ cooldownLeftMs: 2300, cooldownTotalMs: 5000 })] } });
    expect(key("qmj_a1").getAttribute("data-state")).toBe("controlled");
    expect(screen.getByTestId("skill-cd-qmj_a1").textContent).toBe("3");
    expect(key("qmj_a1").textContent).not.toContain(th("loc.ui.hud.skill.controlled"));
    expect(key("qmj_a0").textContent).toContain(th("loc.ui.hud.skill.controlled"));
  });

  it("二段窗口关了：冷却从这时才开始，键面回到冷却", () => {
    const h = show({ bar: { ...BAR, skills: [BAR.skills[0]!, base({ recastLeftMs: 1000, recastTotalMs: 4000 })] } });
    h.update({ bar: { ...BAR, skills: [BAR.skills[0]!, base({ recastLeftMs: 0, cooldownLeftMs: 5000, cooldownTotalMs: 5000 })] } });
    expect(key("qmj_a1").getAttribute("data-state")).toBe("cooldown");
    expect(screen.queryByTestId("skill-recast-qmj_a1")).toBeNull();
  });

  it("条件没满足：键禁用，点它显示条件原因，不提交", () => {
    const h = show({ bar: { ...BAR, skills: [BAR.skills[0]!, base({ conditionReason: "需要目标带有破绽（1 层）" })] } });
    expect(key("qmj_a1").getAttribute("data-state")).toBe("condition");
    pointer(key("qmj_a1"), "pointerdown", 10, 10);
    pointer(key("qmj_a1"), "pointerup", 10, 10);
    expect(screen.getByTestId("hud-reason").textContent).toBe("需要目标带有破绽（1 层）");
    expect(h.casts).toEqual([]);
  });
});

describe("UI-HUD-003 技能区：按下、拖拽指向与取消区", () => {
  it("点一下（没拖出 24 像素）：提交默认指向的意图，一次只提交一次", () => {
    const h = show();
    pointer(key("qmj_a1"), "pointerdown", 100, 100);
    pointer(key("qmj_a1"), "pointermove", 100, 124);
    pointer(key("qmj_a1"), "pointerup", 100, 124);
    // 浏览器随后补发的 click（detail 为 1）不能再提交一次。
    fireEvent.click(key("qmj_a1"), { detail: 1 });
    expect(h.casts).toEqual([{ skillId: "qmj_a1", aim: { kind: "quick" } }]);
    expect(h.aims.every((a) => a === null)).toBe(true);
  });

  it("按住拖出超过 24 像素进入指向：持续给世界层预览向量；松手提交带方向的意图", () => {
    const h = show();
    pointer(key("qmj_a1"), "pointerdown", 100, 100);
    pointer(key("qmj_a1"), "pointermove", 100, 130);
    expect(h.aims.at(-1)).toEqual({ skillId: "qmj_a1", dxPx: 0, dyPx: 30, lengthPx: 30, fraction: 30 / AIM_MAX, cancel: false });
    pointer(key("qmj_a1"), "pointermove", 140, 160);
    pointer(key("qmj_a1"), "pointerup", 140, 160);
    expect(h.casts).toEqual([{ skillId: "qmj_a1", aim: { kind: "drag", dxPx: 40, dyPx: 60, lengthPx: Math.hypot(40, 60), fraction: Math.hypot(40, 60) / AIM_MAX } }]);
    expect(h.aims.at(-1)).toBeNull();
  });

  it("指向期间显示取消区；松手后取消区消失", () => {
    show();
    expect(screen.getByTestId("skill-cancel").getAttribute("data-active")).toBe("false");
    pointer(key("qmj_a1"), "pointerdown", 100, 100);
    pointer(key("qmj_a1"), "pointermove", 100, 140);
    expect(screen.getByTestId("skill-cancel").getAttribute("data-active")).toBe("true");
    pointer(key("qmj_a1"), "pointerup", 100, 140);
    expect(screen.getByTestId("skill-cancel").getAttribute("data-active")).toBe("false");
  });

  it("取消区所在的格随指向显隐：空闲时格标 data-active=false（放行点击到世界层），指向时为 true", () => {
    show();
    const slot = (): HTMLElement => screen.getByTestId("hud-slot-skill-cancel");
    expect(slot().getAttribute("data-active")).toBe("false");
    pointer(key("qmj_a1"), "pointerdown", 100, 100);
    pointer(key("qmj_a1"), "pointermove", 100, 140);
    expect(slot().getAttribute("data-active")).toBe("true");
    pointer(key("qmj_a1"), "pointerup", 100, 140);
    expect(slot().getAttribute("data-active")).toBe("false");
  });

  it("拖入取消区松手：不提交、不进入等待或冷却", () => {
    const h = show();
    pointer(key("qmj_a1"), "pointerdown", 340, 200);
    pointer(key("qmj_a1"), "pointermove", 340, 100);
    pointer(key("qmj_a1"), "pointermove", 340, 40);
    expect(h.aims.at(-1)).toMatchObject({ cancel: true });
    expect(screen.getByTestId("skill-cancel").getAttribute("data-hover")).toBe("true");
    pointer(key("qmj_a1"), "pointerup", 340, 40);
    expect(h.casts).toEqual([]);
    expect(h.aims.at(-1)).toBeNull();
    expect(key("qmj_a1").getAttribute("data-state")).toBe("ready");
    expect(key("qmj_a1").getAttribute("aria-busy")).not.toBe("true");
  });

  it("系统取消了这次触摸（pointercancel）：不提交", () => {
    const h = show();
    pointer(key("qmj_a1"), "pointerdown", 100, 100);
    pointer(key("qmj_a1"), "pointermove", 100, 150);
    pointer(key("qmj_a1"), "pointercancel", 100, 150);
    expect(h.casts).toEqual([]);
    expect(h.aims.at(-1)).toBeNull();
  });

  it("单体技能不进入指向：拖动也按点按提交", () => {
    const h = show();
    pointer(key("qmj_a0"), "pointerdown", 100, 100);
    pointer(key("qmj_a0"), "pointermove", 100, 180);
    pointer(key("qmj_a0"), "pointerup", 100, 180);
    expect(h.casts).toEqual([{ skillId: "qmj_a0", aim: { kind: "quick" } }]);
    expect(h.aims).toEqual([]);
  });

  it("键盘激活（回车或空格触发的 click）：一次只提交一次", () => {
    const h = show();
    fireEvent.click(key("qmj_a1"), { detail: 0 });
    expect(h.casts).toEqual([{ skillId: "qmj_a1", aim: { kind: "quick" } }]);
  });

  it("禁用的键不进入指向", () => {
    const h = show({ net: "down" });
    pointer(key("qmj_a1"), "pointerdown", 100, 100);
    pointer(key("qmj_a1"), "pointermove", 100, 180);
    pointer(key("qmj_a1"), "pointerup", 100, 180);
    expect(h.casts).toEqual([]);
    expect(h.aims).toEqual([]);
  });
});

describe("UI-HUD-003 技能区：等待与服务端拒绝", () => {
  it("提交后处于等待：键标为 busy、不再接受点按；结果回来后恢复", () => {
    const h = show({ bar: { ...BAR, pendingSkillId: "qmj_a1" } });
    expect(key("qmj_a1").getAttribute("data-state")).toBe("pending");
    expect(key("qmj_a1").getAttribute("aria-busy")).toBe("true");
    pointer(key("qmj_a1"), "pointerdown", 1, 1);
    pointer(key("qmj_a1"), "pointerup", 1, 1);
    expect(h.casts).toEqual([]);
    expect(key("qmj_a2").getAttribute("data-state")).toBe("ready");
    h.update({ bar: BAR });
    expect(key("qmj_a1").getAttribute("data-state")).toBe("ready");
    expect(key("qmj_a1").getAttribute("aria-busy")).not.toBe("true");
  });

  it("服务端拒绝：按钮恢复并显示原因，几秒后消失；同样的原因再来一次重新显示", () => {
    const h = show({ bar: { ...BAR, failure: { skillId: "qmj_a1", text: "技能冷却中。", n: 1 } } });
    expect(screen.getByTestId("hud-reason").textContent).toBe("技能冷却中。");
    expect(key("qmj_a1").getAttribute("data-state")).toBe("ready");
    act(() => void vi.advanceTimersByTime(3000));
    expect(screen.queryByTestId("hud-reason")).toBeNull();
    h.update({ bar: { ...BAR, failure: { skillId: "qmj_a1", text: "技能冷却中。", n: 2 } } });
    expect(screen.getByTestId("hud-reason").textContent).toBe("技能冷却中。");
  });
});

describe("技能栏悬停提示（P1-C19）", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  const hover = (el: HTMLElement): string => {
    fireEvent.pointerEnter(el.closest(".ui-tip-anchor") as HTMLElement);
    act(() => void vi.advanceTimersByTime(2000));
    return screen.getByRole("tooltip").textContent ?? "";
  };

  // 技能提示新版式（总指挥 2026-12-02）：名称与快捷键、耗费、冷却、距离、施放时间、伤害类型、预计伤害、描述、附加效果；缺的项显示“—”。
  const FULL_TIP = { known: true, description: "向前方扇形斩击。", damageType: "DIRECT", cost: { resourceId: "mp", amount: 6 }, windupMs: 400, effect: "命中后减速 2 秒", damage: { min: 120, max: 180 } } as const;
  const row = (id: string): string => screen.getByTestId(`skill-tip-${id}`).textContent ?? "";

  it("点按禁用的键显示原因时，收起该键的悬停提示（两者都在键上方，不叠在一起）", () => {
    show({ bar: { ...EMPTY_SKILL_BAR, skills: [base({})] }, inSafeZone: true });
    const key = screen.getByTestId("skill-key-qmj_a1");
    hover(key);
    pointer(key, "pointerdown", 10, 10);
    pointer(key, "pointerup", 10, 10);
    expect(screen.getByTestId("hud-reason").textContent).toBe(th("loc.ui.hud.skill.safe_zone"));
    expect(screen.queryByRole("tooltip")).toBeNull();
  });

  it("提示头部带技能图标（界面盘点 2026-12-25：原来只有一行小字名称）", () => {
    show({ bar: { ...EMPTY_SKILL_BAR, skills: [base({ tip: FULL_TIP })] } });
    hover(screen.getByTestId("skill-key-qmj_a1"));
    expect(within(screen.getByTestId("skill-tip-icon")).getByRole("img", { name: "破军斩" })).toBeTruthy();
  });

  it("完整数据：各行按服务端下发值显示", () => {
    show({ bar: { ...EMPTY_SKILL_BAR, skills: [base({ baseCooldownMs: 6000, rangeM: 2.5, tip: FULL_TIP })] } });
    const text = hover(screen.getByTestId("skill-key-qmj_a1"));
    expect(text).toContain("破军斩");
    expect(row("key")).toBe("1");
    expect(row("cost")).toContain(th("loc.ui.hud.skill.tip.cost_value", { amount: 6, resource: th("loc.ui.hud.self.mp") }));
    expect(row("cooldown")).toContain(th("loc.ui.hud.skill.tip.seconds", { seconds: 6 }));
    expect(row("range")).toContain(th("loc.ui.hud.skill.tip.meters", { meters: 2.5 }));
    expect(row("cast")).toContain(th("loc.ui.hud.skill.tip.seconds", { seconds: 0.4 }));
    expect(row("damage_type")).toContain(th("loc.ui.hud.skill.tip.dtype_direct"));
    expect(row("damage")).toContain(th("loc.ui.hud.skill.tip.damage_range", { min: 120, max: 180 }));
    expect(row("description")).toBe("向前方扇形斩击。");
    expect(row("effect")).toContain("命中后减速 2 秒");
  });

  it("缺的项显示“—”：没有描述、没有附加效果、伤害类型未知、施放时间未知、距离未知", () => {
    show({ bar: { ...EMPTY_SKILL_BAR, skills: [base({ rangeM: Number.POSITIVE_INFINITY, tip: NO_SKILL_TIP })] } });
    hover(screen.getByTestId("skill-key-qmj_a1"));
    const dash = th("loc.ui.hud.skill.tip.none");
    for (const id of ["range", "cast", "damage_type", "description", "effect"]) expect(row(id), id).toContain(dash);
    expect(row("cost")).toContain(dash);
  });

  // 总指挥 2026-12-29：有施放条件的技能在距离下面列条件，不满足用警示色、满足用普通色。
  it("有施放条件时列条件行：不满足标 data-met=false，满足标 true；没有条件时没有这一块", () => {
    const conditions = [{ text: "需要目标带有兽印（1 层）", met: false }, { text: "需要自身带有剑气（2 层）", met: true }];
    show({ bar: { ...EMPTY_SKILL_BAR, skills: [base({ tip: { ...FULL_TIP, conditions } })] } });
    hover(screen.getByTestId("skill-key-qmj_a1"));
    const lines = screen.getAllByTestId("skill-tip-condition");
    expect(lines.map((l) => [l.textContent, l.getAttribute("data-met")])).toEqual([["需要目标带有兽印（1 层）", "false"], ["需要自身带有剑气（2 层）", "true"]]);
    cleanup();
    show({ bar: { ...EMPTY_SKILL_BAR, skills: [base({ tip: FULL_TIP })] } });
    hover(screen.getByTestId("skill-key-qmj_a1"));
    expect(screen.queryByTestId("skill-tip-conditions")).toBeNull();
  });

  it("瞬发、耗费 0、以自己为中心：写“瞬发”“无消耗”“自身周围”；不造成伤害时没有预计伤害一行", () => {
    show({ bar: { ...EMPTY_SKILL_BAR, skills: [base({ rangeM: 0, tip: { ...FULL_TIP, cost: null, windupMs: 0, damage: null, damageType: null } })] } });
    hover(screen.getByTestId("skill-key-qmj_a1"));
    expect(row("cast")).toContain(th("loc.ui.hud.skill.tip.instant"));
    expect(row("cost")).toContain(th("loc.ui.hud.skill.tip.free"));
    expect(row("range")).toContain(th("loc.ui.hud.skill.tip.self_range"));
    expect(screen.queryByTestId("skill-tip-damage")).toBeNull();
    // 伤害类型为空串＝不造成伤害的技能：伤害类型行也隐藏（后端答复 2026-12-02）。
    expect(screen.queryByTestId("skill-tip-damage_type")).toBeNull();
  });

  it("伤害类型是没见过的新取值：按通用文案“伤害”显示，不报错", () => {
    show({ bar: { ...EMPTY_SKILL_BAR, skills: [base({ tip: { ...FULL_TIP, damageType: "SOMETHING_NEW" } })] } });
    hover(screen.getByTestId("skill-key-qmj_a1"));
    expect(row("damage_type")).toBe(th("loc.ui.hud.skill.tip.damage_type") + th("loc.ui.hud.skill.tip.dtype_other"));
  });

  it("基础冷却为 0 也写出来（0 秒）", () => {
    show({ bar: { ...EMPTY_SKILL_BAR, skills: [base({ baseCooldownMs: 0, tip: FULL_TIP })] } });
    hover(screen.getByTestId("skill-key-qmj_a1"));
    expect(row("cooldown")).toContain(th("loc.ui.hud.skill.tip.seconds", { seconds: 0 }));
  });

  it("未开放的技能位：说明随境界提升开放", () => {
    show({ bar: { ...EMPTY_SKILL_BAR, skills: [base({})] } });
    expect(hover(screen.getByTestId("skill-slot-empty-s4"))).toContain(th("loc.ui.hud.skill.slot_locked_reason"));
  });
});

describe("UI-HUD-003 技能区：加载、空与图标", () => {
  it("加载中：只显示加载提示，没有技能键", () => {
    show({ phase: "loading", bar: EMPTY_SKILL_BAR });
    expect(screen.getByTestId("hud-skill-note").textContent).toBe(th("loc.ui.hud.skill.loading"));
    expect(screen.queryAllByRole("button")).toEqual([]);
  });

  it("没有装配技能：提示尚未装配", () => {
    show({ bar: EMPTY_SKILL_BAR });
    expect(screen.getByTestId("hud-skill-note").textContent).toBe(th("loc.ui.hud.skill.empty"));
  });

  it("PC 技能栏（DEC-2026-167）：普攻加两排 20 格，每格显示快捷键", () => {
    show();
    const bar = screen.getByTestId("hud-skillbar");
    const keys = [...bar.querySelectorAll(".hud-skill__key")].map((e) => e.textContent);
    expect(keys).toEqual(["Space", "1", "2", "3", "4", "5", "6", "7", "8", "9", "0", "Q", "W", "E", "R", "T", "Y", "U", "I", "O", "P"]);
    expect(screen.getByTestId("skill-key-qmj_a0").querySelector(".hud-skill__key")?.textContent).toBe("Space");
    expect(screen.getByTestId("skill-slot-empty-s5").querySelector(".hud-skill__key")?.textContent).toBe("5");
  });

  it("门派技能位总有三个：没装配的位显示锁定空槽（带锁形标记），点按只显示原因、不提交", () => {
    const { casts } = show({ bar: { ...EMPTY_SKILL_BAR, skills: SKILLS.slice(0, 2) } });
    const empties = screen.getAllByTestId(/^skill-slot-empty-/u);
    expect(empties.map((e) => e.dataset["testid"])).toEqual(["s2", "s3", "s4", "s5", "s6", "s7", "s8"].map((x) => `skill-slot-empty-${x}`));
    for (const e of empties) {
      expect(e.getAttribute("aria-disabled")).toBe("true");
      expect(e.dataset["state"]).toBe("locked");
      expect(e.getAttribute("aria-label")).toBe(th("loc.ui.hud.skill.slot_locked"));
      expect(e.querySelector(".hud-skill__lock"), "锁形标记").not.toBeNull();
    }
    fireEvent(empties[0] as HTMLElement, new FakePointerEvent("pointerdown", { clientX: 1, clientY: 1 }));
    expect(screen.getByTestId("hud-reason").textContent).toBe(th("loc.ui.hud.skill.slot_locked_reason"));
    expect(casts).toEqual([]);
  });

  it("装配了但未解锁的技能：图标压暗并叠锁形标记", () => {
    show({ bar: { ...EMPTY_SKILL_BAR, skills: [SKILLS[0] as HudSkill, base({ unlocked: false })] } });
    const key = screen.getByTestId("skill-key-qmj_a1");
    expect(key.dataset["state"]).toBe("locked");
    expect(key.querySelector(".hud-skill__lock")).not.toBeNull();
  });

  it("技能图标由注入的渲染函数按资源 ID 提供", () => {
    const icon = vi.fn((_id: string, label: string) => <span role="img" aria-label={`图标:${label}`} />);
    show({ icon });
    expect(icon.mock.calls.map((c) => c[0])).toContain("SKL_QMJA1_DEFAULT_ICON_V001");
  });
});
