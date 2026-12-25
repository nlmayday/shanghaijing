// @vitest-environment jsdom
// P2-C15 首领条（UI-HUD-005 首领部分；10§5 阶段演出不超过 1 秒、不全屏白闪）：
// 妖王战时上方的宽血条：名字、生命、第几阶段、正在施放的技能、本人贡献对门槛与是否达标。
import { act, cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { th } from "../../../i18n/hud";
import { BossBar, PHASE_CUE_MS } from "./BossBar";
import type { HudBoss } from "./hud-types";

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

const BOSS: HudBoss = { phaseIndex: 1, phaseCount: 3, thresholdsBps: [7000, 3500], castingSkillId: null, contribution: null };
const show = (boss: Partial<HudBoss> = {}, hp = 800) => <BossBar name="九尾狐王" hp={hp} hpMax={1000} boss={{ ...BOSS, ...boss }} />;

describe("首领条", () => {
  it("名字、生命、第几阶段；没收到阶段时不写阶段", () => {
    const { rerender } = render(show());
    const bar = screen.getByTestId("hud-boss");
    expect(bar.textContent).toContain("九尾狐王");
    expect(screen.getByTestId("hud-boss-phase").textContent).toBe(th("loc.ui.hud.boss.phase", { index: 1, count: 3 }));
    rerender(show({ phaseIndex: null, phaseCount: null }));
    expect(screen.queryByTestId("hud-boss-phase")).toBeNull();
  });

  it("正在施放：写技能名；没有文案的技能不写", () => {
    const { rerender } = render(show({ castingSkillId: "qmj_a1" }));
    expect(screen.getByTestId("hud-boss-cast").textContent).toBe(th("loc.ui.hud.boss.casting", { skill: "破军斩" }));
    rerender(show({ castingSkillId: "no_such_skill" }));
    expect(screen.queryByTestId("hud-boss-cast")).toBeNull();
  });

  it("贡献：写份额对门槛（一位小数百分比），达标与未达标各有标记", () => {
    const { rerender } = render(show({ contribution: { bps: 125, thresholdBps: 300, eligible: false } }));
    const c = screen.getByTestId("hud-boss-contribution");
    expect(c.textContent).toContain(th("loc.ui.hud.boss.contribution", { share: "1.2", threshold: "3.0" }));
    expect(c.getAttribute("data-eligible")).toBe("false");
    expect(c.textContent).toContain(th("loc.ui.hud.boss.not_eligible"));
    rerender(show({ contribution: { bps: 450, thresholdBps: 300, eligible: true } }));
    expect(screen.getByTestId("hud-boss-contribution").getAttribute("data-eligible")).toBe("true");
    expect(screen.getByTestId("hud-boss-contribution").textContent).toContain(th("loc.ui.hud.boss.eligible"));
  });

  it("阶段切换：短暂提示（不超过 1 秒），之后恢复", () => {
    vi.useFakeTimers();
    const { rerender } = render(show());
    expect(screen.getByTestId("hud-boss").getAttribute("data-shift")).toBe("false");
    rerender(show({ phaseIndex: 2 }));
    expect(screen.getByTestId("hud-boss").getAttribute("data-shift")).toBe("true");
    expect(PHASE_CUE_MS).toBeLessThanOrEqual(1000);
    act(() => vi.advanceTimersByTime(PHASE_CUE_MS));
    expect(screen.getByTestId("hud-boss").getAttribute("data-shift")).toBe("false");
  });
});

describe("没达标的原因（P2-C15）", () => {
  it("份额不到门槛：写还差多少（一位小数百分比，向上取，不会显示得比实际少）", () => {
    render(show({ contribution: { bps: 125, thresholdBps: 300, eligible: false } }));
    expect(screen.getByTestId("hud-boss-reason").textContent).toBe(th("loc.ui.hud.boss.reason_short", { gap: "1.8" }));
  });

  it("份额已到门槛但服务端判未达标：不猜原因；达标时也没有原因", () => {
    const { rerender } = render(show({ contribution: { bps: 320, thresholdBps: 300, eligible: false } }));
    expect(screen.queryByTestId("hud-boss-reason")).toBeNull();
    rerender(show({ contribution: { bps: 450, thresholdBps: 300, eligible: true } }));
    expect(screen.queryByTestId("hud-boss-reason")).toBeNull();
  });
});

describe("阶段刻度（S07g：70%、35%）", () => {
  it("每条血线一个刻度，位置按万分比；已经过了的刻度标为已过", () => {
    render(show({}, 500));
    const marks = screen.getAllByTestId("hud-boss-mark");
    expect(marks.map((m) => m.style.left)).toEqual(["70%", "35%"]);
    expect(marks.map((m) => m.getAttribute("data-passed"))).toEqual(["true", "false"]);
  });

  it("没有阶段：没有刻度", () => {
    render(show({ thresholdsBps: [], phaseIndex: null, phaseCount: null }));
    expect(screen.queryAllByTestId("hud-boss-mark")).toHaveLength(0);
  });
});
