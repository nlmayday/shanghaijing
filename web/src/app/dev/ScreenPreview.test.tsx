// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { tb } from "../../i18n/bag";
import { tc } from "../../i18n/character";
import { tr } from "../../i18n/realm-panel";
import { tsp } from "../../i18n/shop";
import { tq } from "../../i18n/quest";
import { tt } from "../../i18n/tutorial";
import { tw } from "../../i18n/warehouse";
import ScreenPreview from "./ScreenPreview";

afterEach(cleanup);

describe("整屏预览页", () => {
  it("s=hud&win=1：HUD 上叠一个可拖动的窗口式面板（P1-C19 截图验收用，P1 还没有游戏内面板）", () => {
    window.location.hash = "#/dev/screens?s=hud&win=1";
    render(<ScreenPreview />);
    const win = screen.getByRole("dialog");
    expect(win.classList.contains("ui-window--inline")).toBe(false);
    expect(screen.getByTestId("hud")).toBeTruthy();
  });

  it("s=hud&win=panels：HUD 上叠背包与角色总览两个窗口外壳（P2 界面骨架截图验收用）", () => {
    window.location.hash = "#/dev/screens?s=hud&win=panels";
    render(<ScreenPreview />);
    expect(screen.getByRole("dialog", { name: tb("loc.ui.bag.title") }).querySelector("[data-screen='UI-BAG-001']")).not.toBeNull();
    expect(screen.getByRole("dialog", { name: tc("loc.ui.char.title") }).querySelector("[data-screen='UI-CHAR-001']")).not.toBeNull();
  });

  it("s=hud&win=warehouse：HUD 上叠角色仓库窗口外壳（P2-C05 截图验收用）", () => {
    window.location.hash = "#/dev/screens?s=hud&win=warehouse";
    render(<ScreenPreview />);
    const win = screen.getByRole("dialog", { name: tw("loc.ui.wh.title.window") });
    expect(win.querySelector("[data-screen='UI-WH-001']")).not.toBeNull();
    expect(win.closest("[data-viewport='hud-pc']")).not.toBeNull();
  });

  it("s=hud&win=realm：HUD 上叠境界与功法窗口外壳（P2-C06 截图验收用）", () => {
    window.location.hash = "#/dev/screens?s=hud&win=realm";
    render(<ScreenPreview />);
    const win = screen.getByRole("dialog", { name: tr("loc.ui.realm.title") });
    expect(win.querySelector("[data-screen='UI-REALM-001']")).not.toBeNull();
    expect(win.closest("[data-viewport='hud-pc']")).not.toBeNull();
  });

  it("s=hud&win=shop：HUD 上叠商店窗口外壳（P2-C07 截图验收用）", () => {
    window.location.hash = "#/dev/screens?s=hud&win=shop";
    render(<ScreenPreview />);
    const win = screen.getByRole("dialog", { name: tsp("loc.ui.shop.title") });
    expect(win.querySelector("[data-screen='UI-SHOP-001']")).not.toBeNull();
    expect(win.closest("[data-viewport='hud-pc']")).not.toBeNull();
  });

  it("s=hud&win=quest：HUD 上叠任务窗口外壳（P2-C08 截图验收用），日志与详情两个界面都在", () => {
    window.location.hash = "#/dev/screens?s=hud&win=quest";
    render(<ScreenPreview />);
    const win = screen.getByRole("dialog", { name: tq("loc.ui.quest.title") });
    expect(win.querySelector("[data-screen='UI-QUEST-001']")).not.toBeNull();
    expect(win.querySelector("[data-screen='UI-QUEST-002']")).not.toBeNull();
    expect(win.closest("[data-viewport='hud-pc']")).not.toBeNull();
  });

  it("HUD 样张带任务追踪示例条目", () => {
    window.location.hash = "#/dev/screens?s=hud";
    render(<ScreenPreview />);
    expect(screen.getAllByTestId("hud-quest-entry").length).toBeGreaterThan(0);
  });

  it("s=hud&tutorial=1：HUD 上叠新手引导第一步（P2-C09 截图验收用）：HUD 只剩移动提示与目标光圈", () => {
    window.location.hash = "#/dev/screens?s=hud&tutorial=1";
    render(<ScreenPreview />);
    expect(screen.getByTestId("tutorial-overlay").closest("[data-viewport='hud-pc']")).not.toBeNull();
    expect(screen.getByText(tt("loc.ui.tutorial.sample.step1.hint"))).toBeTruthy();
    expect(screen.getByTestId("tutorial-move")).toBeTruthy();
    expect(screen.getByTestId("tutorial-marker")).toBeTruthy();
    expect(screen.queryByTestId("hud-slot-self")).toBeNull();
    expect(screen.queryByTestId("hud-slot-minimap")).toBeNull();
    expect(screen.queryAllByTestId("hud-quest-entry")).toEqual([]);
  });

  it("s=hud&tutorial=1&step=2：显示第二步，HUD 放出自身框、目标框与普攻", () => {
    window.location.hash = "#/dev/screens?s=hud&tutorial=1&step=2";
    render(<ScreenPreview />);
    expect(screen.getByText(tt("loc.ui.tutorial.sample.step2.hint"))).toBeTruthy();
    expect(screen.getByTestId("hud-slot-self")).toBeTruthy();
    expect(screen.getByTestId("hud-slot-target")).toBeTruthy();
    expect(screen.queryByTestId("hud-slot-minimap")).toBeNull();
  });

  it("不带 win 参数时没有窗口", () => {
    window.location.hash = "#/dev/screens?s=hud";
    render(<ScreenPreview />);
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});
