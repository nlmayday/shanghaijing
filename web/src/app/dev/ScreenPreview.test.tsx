// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { tb } from "../../i18n/bag";
import { tc } from "../../i18n/character";
import { tr } from "../../i18n/realm-panel";
import { tsp } from "../../i18n/shop";
import { tq } from "../../i18n/quest";
import { tm } from "../../i18n/map";
import { tt } from "../../i18n/tutorial";
import { tw } from "../../i18n/warehouse";
import { tset } from "../../i18n/settings";
import { trd } from "../../i18n/role-delete";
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

  it("s=hud&win=map：HUD 上叠地图窗口外壳（P2-C10 截图验收用），默认世界地图；&tab=region 打开区域地图", () => {
    window.location.hash = "#/dev/screens?s=hud&win=map";
    render(<ScreenPreview />);
    const win = screen.getByRole("dialog", { name: tm("loc.ui.map.title") });
    expect(win.querySelector("[data-screen='UI-MAP-001']")).not.toBeNull();
    expect(win.closest("[data-viewport='hud-pc']")).not.toBeNull();
    cleanup();
    window.location.hash = "#/dev/screens?s=hud&win=map&tab=region";
    render(<ScreenPreview />);
    expect(screen.getByRole("dialog", { name: tm("loc.ui.map.title") }).querySelector("[data-screen='UI-MAP-002']")).not.toBeNull();
  });

  it("s=hud&win=teleport：HUD 上叠传送确认框（P2-C10）", () => {
    window.location.hash = "#/dev/screens?s=hud&win=teleport";
    render(<ScreenPreview />);
    expect(screen.getByRole("dialog", { name: tm("loc.ui.map.teleport.title") }).closest("[data-screen='UI-MAP-003']")).not.toBeNull();
  });

  it("s=hud&recall=channel|interrupted|cooldown|resumed：HUD 显示回城读条（P2-C10）；小地图带营地、界碑、出口、任务目标标记", () => {
    for (const r of ["channel", "interrupted", "cooldown", "resumed"]) {
      window.location.hash = `#/dev/screens?s=hud&recall=${r}`;
      render(<ScreenPreview />);
      expect(screen.getByTestId("hud-recall"), r).toBeTruthy();
      cleanup();
    }
    window.location.hash = "#/dev/screens?s=hud";
    render(<ScreenPreview />);
    expect(screen.queryByTestId("hud-recall")).toBeNull();
    for (const kind of ["camp", "waystone", "exit", "quest"]) expect(screen.getByTestId("hud-minimap").querySelector(`[data-mark='${kind}']`), kind).not.toBeNull();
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

  it("s=hud&win=settings[&tab=controls]：HUD 上叠设置窗口外壳（P2-C11）", () => {
    window.location.hash = "#/dev/screens?s=hud&win=settings&tab=controls";
    render(<ScreenPreview />);
    const win = screen.getByRole("dialog", { name: tset("loc.ui.settings.title") });
    expect(win.querySelector("[data-screen='UI-SET-001']")).not.toBeNull();
    expect(win.querySelector("[data-setting='auto_attack']")).not.toBeNull();
  });

  it("s=roster&del=recycle|confirm|quota：选角屏带删除入口与回收期角色，confirm、quota 叠删除确认框（P2-C11）", () => {
    window.location.hash = "#/dev/screens?s=roster&del=recycle";
    render(<ScreenPreview />);
    expect(screen.getByTestId("role-recycle-c2")).toBeTruthy();
    expect(screen.queryByRole("dialog")).toBeNull();
    cleanup();
    window.location.hash = "#/dev/screens?s=roster&del=quota";
    render(<ScreenPreview />);
    expect(screen.getByRole("dialog", { name: trd("loc.ui.role_del.title") }).textContent).toContain(trd("loc.ui.role_del.block.quota"));
  });

  it("s=hud&loot=near|full|taken：HUD 右下显示拾取列表（P2-C13）；不带 loot 时不显示", () => {
    for (const mode of ["near", "full", "taken"]) {
      window.location.hash = `#/dev/screens?s=hud&loot=${mode}`;
      render(<ScreenPreview />);
      const slot = screen.getByTestId("hud-slot-loot-list");
      expect(slot.querySelector("[data-screen='UI-HUD-004']"), mode).not.toBeNull();
      if (mode === "full") expect(screen.getByTestId("loot-bag-full")).toBeTruthy();
      if (mode === "taken") expect(screen.getByTestId("loot-notice-robe")).toBeTruthy();
      cleanup();
    }
    window.location.hash = "#/dev/screens?s=hud";
    render(<ScreenPreview />);
    expect(screen.queryByTestId("hud-slot-loot-list")).toBeNull();
  });

  it("不带 win 参数时没有窗口", () => {
    window.location.hash = "#/dev/screens?s=hud";
    render(<ScreenPreview />);
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});
