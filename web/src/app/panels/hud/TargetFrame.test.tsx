// @vitest-environment jsdom
// P2-C15：稀有怪的异种词缀在名称旁显示识别标记（名字前缀之外再给一枚“异种”标记，不只靠文字）。
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { th } from "../../../i18n/hud";
import { TargetFrame } from "./TargetFrame";
import type { HudTarget } from "./hud-types";

afterEach(cleanup);

const icon = (id: string, label: string) => <i data-icon={id}>{label}</i>;
const target = (affixNameKey: string): HudTarget => ({
  id: "7", kind: "monster", name: "", templateId: "m106", artId: "", classId: "", hp: 40, hpMax: 90, shield: 0, distanceM: 4, statuses: [], rank: "rare", affixNameKey, returning: false,
});

describe("目标框：异种词缀标记", () => {
  it("带异种词缀：名称旁有标记，提示里写词缀名", () => {
    render(<TargetFrame target={target("loc.monster.affix.rift.name")} icon={icon} />);
    const mark = screen.getByTestId("hud-target-variant");
    expect(mark.textContent).toBe(th("loc.ui.hud.target.variant"));
    expect(mark.getAttribute("title")).toBe(th("loc.monster.affix.rift.name"));
  });

  it("没有词缀：不出标记", () => {
    render(<TargetFrame target={target("")} icon={icon} />);
    expect(screen.queryByTestId("hud-target-variant")).toBeNull();
  });
});

// 总指挥 2026-12-26：词缀前缀用品阶色（稀有、精英分色，取 tokens），怪物名保持原色。
describe("目标框：词缀前缀按品阶上色", () => {
  it("前缀单独一段并标品阶，名字整体仍是“词缀名·怪物名”", () => {
    render(<TargetFrame target={target("loc.monster.affix.rift.name")} icon={icon} />);
    const affix = screen.getByTestId("hud-target-affix");
    expect(affix.textContent).toBe(`${th("loc.monster.affix.rift.name")}·`);
    expect(affix.getAttribute("data-rank")).toBe("rare");
    expect(screen.getByTestId("hud-target-name").textContent?.startsWith(affix.textContent ?? "")).toBe(true);
  });

  it("没有词缀：没有前缀段", () => {
    render(<TargetFrame target={target("")} icon={icon} />);
    expect(screen.queryByTestId("hud-target-affix")).toBeNull();
  });
});
