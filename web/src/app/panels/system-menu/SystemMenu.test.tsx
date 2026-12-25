// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { t } from "../../../i18n";
import { th } from "../../../i18n/hud";
import { SystemMenu, type SystemMenuProps } from "./SystemMenu";

afterEach(cleanup);

// 系统菜单（总指挥 2026-12-02，用户试玩意见：没有退出、换账号、切角色的入口）。
function open(over: Partial<SystemMenuProps> = {}): SystemMenuProps {
  const p: SystemMenuProps = { inCombat: false, onBackToRoster: vi.fn(), onSwitchAccount: vi.fn(), onSettings: vi.fn(), onExit: vi.fn(), onClose: vi.fn(), ...over };
  render(<SystemMenu {...p} />);
  return p;
}

const item = (label: string): HTMLElement => screen.getByRole("button", { name: label });

describe("系统菜单", () => {
  it("四项：返回角色选择、切换账号、设置、退出游戏，另有继续游戏", () => {
    open();
    for (const label of [th("loc.ui.hud.menu.roster"), th("loc.ui.hud.menu.switch_account"), th("loc.ui.hud.menu.settings"), th("loc.ui.hud.menu.exit"), th("loc.ui.hud.menu.resume")]) expect(item(label)).toBeTruthy();
  });

  it("不在战斗中：直接执行", () => {
    const p = open();
    fireEvent.click(item(th("loc.ui.hud.menu.roster")));
    expect(p.onBackToRoster).toHaveBeenCalledTimes(1);
    fireEvent.click(item(th("loc.ui.hud.menu.settings")));
    expect(p.onSettings).toHaveBeenCalledTimes(1);
    fireEvent.click(item(th("loc.ui.hud.menu.resume")));
    expect(p.onClose).toHaveBeenCalledTimes(1);
  });

  it("战斗中返回角色选择、切换账号、退出都要二次确认；取消不执行", () => {
    const p = open({ inCombat: true });
    fireEvent.click(item(th("loc.ui.hud.menu.switch_account")));
    expect(p.onSwitchAccount).not.toHaveBeenCalled();
    const dialog = screen.getByRole("dialog", { name: th("loc.ui.hud.menu.combat_confirm.title") });
    fireEvent.click(within(dialog).getByRole("button", { name: t("loc.ui.common.cancel") }));
    expect(p.onSwitchAccount).not.toHaveBeenCalled();
    fireEvent.click(item(th("loc.ui.hud.menu.exit")));
    const again = screen.getByRole("dialog", { name: th("loc.ui.hud.menu.combat_confirm.title") });
    fireEvent.click(within(again).getByRole("button", { name: th("loc.ui.hud.menu.combat_confirm.ok") }));
    expect(p.onExit).toHaveBeenCalledTimes(1);
  });

  it("设置在战斗中也不用确认", () => {
    const p = open({ inCombat: true });
    fireEvent.click(item(th("loc.ui.hud.menu.settings")));
    expect(p.onSettings).toHaveBeenCalledTimes(1);
  });

  it("打开时焦点在“继续游戏”；菜单里按 Esc 关闭（键盘焦点在菜单内时世界层不处理 Esc）", () => {
    const p = open();
    expect(document.activeElement).toBe(item(th("loc.ui.hud.menu.resume")));
    fireEvent.keyDown(item(th("loc.ui.hud.menu.roster")), { key: "Escape" });
    expect(p.onClose).toHaveBeenCalledTimes(1);
  });

  it("二次确认打开时 Esc 只关确认框，不关菜单", () => {
    const p = open({ inCombat: true });
    fireEvent.click(item(th("loc.ui.hud.menu.exit")));
    fireEvent.keyDown(screen.getAllByRole("dialog").at(-1) as HTMLElement, { key: "Escape" });
    expect(p.onClose).not.toHaveBeenCalled();
    expect(screen.getAllByRole("dialog")).toHaveLength(1);
  });
});

describe("UI-LOGOUT-001：申请注销账号没有后端，入口显示“未开放”", () => {
  it("注销账号一项禁用，带未开放小标与说明；点了什么都不发生", () => {
    const p = open();
    const item = screen.getByTestId("system-menu-delete-account");
    expect(item.textContent).toContain(th("loc.ui.hud.menu.delete_account"));
    expect(item.textContent).toContain(t("loc.ui.common.unopened.tag"));
    const button = within(item).getByRole("button");
    expect(button.getAttribute("aria-disabled")).toBe("true");
    fireEvent.click(button);
    expect(p.onExit).not.toHaveBeenCalled();
    expect(p.onSwitchAccount).not.toHaveBeenCalled();
    expect(screen.queryByRole("dialog", { name: th("loc.ui.hud.menu.combat_confirm.title") })).toBeNull();
  });
});
